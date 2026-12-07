package generate

import (
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"regexp"
	"strconv"
	"strings"

	"community-climate-justice-archive/data"
)

// Stories on the map
//
// A story's Location field can hold coordinates in one of these forms:
//
//   - "52.5094, -2.0844"            latitude, longitude (how NocoDB's map field saves a point)
//   - "[-2.0844,52.5094]"           [longitude, latitude] (a point copied from /map-coordinates.html)
//   - "[[-2.08,52.50],[-2.07,52.51],...]"
//     a list of [longitude, latitude] corners (an area copied from /map-coordinates.html)
//
// Anything else, such as a place name ("Saltwells Nature Reserve"), is left
// off the map.

// latLngPattern matches "lat, lng": two numbers separated by a comma.
var latLngPattern = regexp.MustCompile(`^\s*(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)\s*$`)

// mapGeometry is a GeoJSON geometry: a Point or a Polygon.
type mapGeometry struct {
	Type        string `json:"type"`
	Coordinates any    `json:"coordinates"`
}

// mapStoryProperties is what the map shows for a story when it's clicked.
type mapStoryProperties struct {
	Title string `json:"title"`
	URL   string `json:"url"`
	Thumb string `json:"thumb,omitempty"`
}

type mapFeature struct {
	Type       string             `json:"type"`
	Geometry   mapGeometry        `json:"geometry"`
	Properties mapStoryProperties `json:"properties"`
}

type mapFeatureCollection struct {
	Type     string       `json:"type"`
	Features []mapFeature `json:"features"`
}

// parseLocation turns a story's Location into a map geometry. ok is false
// when the location isn't coordinates (empty, a place name, or malformed).
func parseLocation(location string) (geometry mapGeometry, ok bool) {
	location = strings.TrimSpace(location)
	if location == "" {
		return mapGeometry{}, false
	}

	// "lat, lng"
	if match := latLngPattern.FindStringSubmatch(location); match != nil {
		lat, _ := strconv.ParseFloat(match[1], 64)
		lng, _ := strconv.ParseFloat(match[2], 64)
		if !validLngLat(lng, lat) {
			return mapGeometry{}, false
		}
		return mapGeometry{Type: "Point", Coordinates: []float64{lng, lat}}, true
	}

	if !strings.HasPrefix(location, "[") {
		return mapGeometry{}, false
	}

	// [lng,lat]
	var point []float64
	if err := json.Unmarshal([]byte(location), &point); err == nil {
		if len(point) != 2 || !validLngLat(point[0], point[1]) {
			return mapGeometry{}, false
		}
		return mapGeometry{Type: "Point", Coordinates: point}, true
	}

	// [[lng,lat],[lng,lat],...]
	var corners [][]float64
	if err := json.Unmarshal([]byte(location), &corners); err != nil {
		return mapGeometry{}, false
	}
	for _, corner := range corners {
		if len(corner) != 2 || !validLngLat(corner[0], corner[1]) {
			return mapGeometry{}, false
		}
	}
	// GeoJSON areas must end where they start.
	if len(corners) > 0 && !samePoint(corners[0], corners[len(corners)-1]) {
		corners = append(corners, corners[0])
	}
	// An area needs at least three corners (four with the closing one).
	if len(corners) < 4 {
		return mapGeometry{}, false
	}
	return mapGeometry{Type: "Polygon", Coordinates: [][][]float64{corners}}, true
}

func validLngLat(lng, lat float64) bool {
	return !math.IsNaN(lng) && !math.IsNaN(lat) &&
		lng >= -180 && lng <= 180 && lat >= -90 && lat <= 90
}

func samePoint(a, b []float64) bool {
	return a[0] == b[0] && a[1] == b[1]
}

// buildMapStoriesJSON returns the stories that have coordinates as a GeoJSON
// FeatureCollection, ready to drop into the map page's script, and how many
// stories it contains.
func buildMapStoriesJSON(stories []data.Story) (template.JS, int, error) {
	collection := mapFeatureCollection{Type: "FeatureCollection", Features: []mapFeature{}}

	for _, story := range stories {
		geometry, ok := parseLocation(story.Location)
		if !ok {
			continue
		}
		collection.Features = append(collection.Features, mapFeature{
			Type:     "Feature",
			Geometry: geometry,
			Properties: mapStoryProperties{
				Title: story.Finding,
				URL:   story.URL,
				Thumb: story.GetStoryImage().ThumbURL,
			},
		})
	}

	// json.Marshal escapes <, > and &, so the result is safe inside <script>.
	jsonData, err := json.Marshal(collection)
	if err != nil {
		return "", 0, fmt.Errorf("failed to marshal map stories: %w", err)
	}
	return template.JS(jsonData), len(collection.Features), nil
}
