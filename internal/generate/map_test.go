package generate

import (
	"reflect"
	"strings"
	"testing"

	"community-climate-justice-archive/data"
)

func TestParseLocation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		location string
		wantType string
		want     any
	}{
		{"lat, lng", "52.5094, -2.0844", "Point", []float64{-2.0844, 52.5094}},
		{"lat,lng no space", " 52.5,-2.08 ", "Point", []float64{-2.08, 52.5}},
		{"[lng,lat]", "[-2.0844,52.5094]", "Point", []float64{-2.0844, 52.5094}},
		{"lat, lng full precision", "52.5154284327348, -2.08554292945046", "Point", []float64{-2.08554292945046, 52.5154284327348}},
		{"[lng,lat] from coordinates page", "[-2.085351,52.508797]", "Point", []float64{-2.085351, 52.508797}},
		{"open area is closed", "[[-2.1,52.5],[-2.0,52.5],[-2.0,52.6]]", "Polygon",
			[][][]float64{{{-2.1, 52.5}, {-2.0, 52.5}, {-2.0, 52.6}, {-2.1, 52.5}}}},
		{"closed area kept", "[[-2.1,52.5],[-2.0,52.5],[-2.0,52.6],[-2.1,52.5]]", "Polygon",
			[][][]float64{{{-2.1, 52.5}, {-2.0, 52.5}, {-2.0, 52.6}, {-2.1, 52.5}}}},
		{"empty", "", "", nil},
		{"place name", "Saltwells Nature Reserve", "", nil},
		{"date", "29/10/21", "", nil},
		{"out of range", "152.5, -2.08", "", nil},
		{"area with two corners", "[[-2.1,52.5],[-2.0,52.5]]", "", nil},
		{"bad corner", "[[-2.1,52.5],[-2.0],[-2.0,52.6]]", "", nil},
		{"broken JSON", "[-2.08,", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseLocation(tc.location)
			if tc.wantType == "" {
				if ok {
					t.Fatalf("parseLocation(%q) = %+v, want no geometry", tc.location, got)
				}
				return
			}
			if !ok {
				t.Fatalf("parseLocation(%q) gave no geometry, want %s", tc.location, tc.wantType)
			}
			if got.Type != tc.wantType || !reflect.DeepEqual(got.Coordinates, tc.want) {
				t.Fatalf("parseLocation(%q) = %s %v, want %s %v", tc.location, got.Type, got.Coordinates, tc.wantType, tc.want)
			}
		})
	}
}

func TestBuildMapStoriesJSONSkipsStoriesWithoutCoordinates(t *testing.T) {
	stories := []data.Story{
		{Finding: "On the map", URL: "/stories/1.html", Location: "52.5, -2.08"},
		{Finding: "A place name", URL: "/stories/2.html", Location: "Dudley Market"},
		{Finding: "No location", URL: "/stories/3.html"},
		{Finding: "</script><b>", URL: "/stories/4.html", Location: "[-2.08,52.5]"},
	}

	got, count, err := buildMapStoriesJSON(stories)
	if err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("count = %d, want 2", count)
	}
	if strings.Contains(string(got), "</script>") {
		t.Fatalf("JSON is not safe inside a script tag: %s", got)
	}
	if !strings.Contains(string(got), "/stories/1.html") || strings.Contains(string(got), "/stories/2.html") {
		t.Fatalf("unexpected stories in JSON: %s", got)
	}
}

func TestMapDescription(t *testing.T) {
	for _, tc := range []struct {
		name        string
		description string
		title       string
		want        string
	}{
		{"plain text", "Frogspawn in the pond.", "Frogs", "Frogspawn in the pond."},
		{"empty", "", "Frogs", ""},
		{"same as title", "Frogs", "Frogs", ""},
		{"starts with title", "Frogs in spring: frogspawn in the pond.", "Frogs in spring", "frogspawn in the pond."},
		{"markdown", "## Spring\n\n**Frogspawn** in the _pond_.\n\n- one\n- two", "Frogs",
			"Spring Frogspawn in the pond. - one - two"},
		{"links and urls", "See [the canal](https://example.com) and https://example.org now", "Canal",
			"See the canal and now"},
		{"html", "First line<br>second <b>line</b>", "Lines", "First line second line"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := mapDescription(tc.description, tc.title); got != tc.want {
				t.Errorf("mapDescription(%q, %q) = %q, want %q", tc.description, tc.title, got, tc.want)
			}
		})
	}
}

func TestMapDescriptionCutsLongText(t *testing.T) {
	long := strings.Repeat("ŵord ", 200)
	got := mapDescription(long, "")
	if !strings.HasSuffix(got, "ŵord…") {
		t.Errorf("long description should end on a whole word with …, got %q", got[len(got)-20:])
	}
	if n := len([]rune(got)); n > mapDescriptionMaxRunes+1 {
		t.Errorf("long description has %d characters, want at most %d", n, mapDescriptionMaxRunes+1)
	}
}
