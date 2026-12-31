package cli

import (
	"reflect"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		opts Options
		rest []string
		err  bool
	}{
		{name: "empty"},
		{name: "claude args pass through", in: []string{"-p", "hi", "--yolo"}, rest: []string{"-p", "hi", "--yolo"}},
		{name: "own then claude", in: []string{"--yolo", "--continue"}, opts: Options{Yolo: true}, rest: []string{"--continue"}},
		{name: "separator", in: []string{"--no-update", "--", "--yolo"}, opts: Options{NoUpdate: true}, rest: []string{"--yolo"}},
		{name: "values", in: []string{"--port", "3000", "--port=80", "--env", "FOO", "--image=x:y", "prompt"},
			opts: Options{Ports: []int{3000, 80}, Env: []string{"FOO"}, Image: "x:y"}, rest: []string{"prompt"}},
		{name: "bad port", in: []string{"--port", "70000"}, err: true},
		{name: "missing value", in: []string{"--env"}, err: true},
		{name: "env with value", in: []string{"--env", "A=b"}, err: true},
		{name: "env equals form with value", in: []string{"--env=A=b"}, err: true},
		{name: "option as image", in: []string{"--image", "--privileged"}, err: true},
		{name: "boolean with value", in: []string{"--yolo=1"}, err: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, rest, err := ParseArgs(tt.in)
			if (err != nil) != tt.err {
				t.Fatalf("err = %v, want error %v", err, tt.err)
			}
			if err != nil {
				return
			}
			if !reflect.DeepEqual(o, tt.opts) {
				t.Errorf("opts = %+v, want %+v", o, tt.opts)
			}
			if len(rest)+len(tt.rest) > 0 && !reflect.DeepEqual(rest, tt.rest) {
				t.Errorf("rest = %q, want %q", rest, tt.rest)
			}
		})
	}
}
