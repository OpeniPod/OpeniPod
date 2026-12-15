package theme

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

func TestPositionedThemeRoundTripAndValidation(t *testing.T) {
	visual := Cassette()
	visual.Version = PositionedVersion
	visual.NowPlaying.Positions = []Position{
		{ID: "back", X: 0, Y: 10000}, {ID: "play_pause", X: 2500, Y: 7682},
	}
	var data bytes.Buffer
	if err := Encode(&data, visual); err != nil {
		t.Fatal(err)
	}
	got, err := Decode(bytes.NewReader(data.Bytes()))
	if err != nil || !reflect.DeepEqual(got, visual) {
		t.Fatalf("round trip: %v, %v", got, err)
	}
	for name, replace := range map[string][2]string{
		"v1_with_positions": {`"version": 2`, `"version": 1`},
		"unknown_id":        {`"back"`, `"execute"`},
		"duplicate_id":      {`"back"`, `"play_pause"`},
		"negative":          {`"x": 2500`, `"x": -1`},
		"above_limit":       {`"y": 10000`, `"y": 10001`},
		"duplicate_key":     {`"x": 0`, `"x": 0, "x": 1`},
		"missing_key":       {`"x": 0,`, ``},
		"case_alias":        {`"x": 0`, `"X": 0`},
		"fraction":          {`"x": 0`, `"x": 1.2`},
	} {
		t.Run(name, func(t *testing.T) {
			doc := strings.Replace(data.String(), replace[0], replace[1], 1)
			if doc == data.String() {
				t.Fatal("bad fixture")
			}
			if _, err := Decode(strings.NewReader(doc)); err == nil {
				t.Fatal("invalid position accepted")
			}
		})
	}
	data.Reset()
	if err := Encode(&data, Default()); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(data.String(), "positions") {
		t.Fatal("changed v1 document shape")
	}
	without := strings.Replace(data.String(), `"version": 1`, `"version": 2`, 1)
	if _, err := Decode(strings.NewReader(without)); err == nil {
		t.Fatal("v2 without placements accepted")
	}
}
