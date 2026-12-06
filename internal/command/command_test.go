package command

import "testing"

func TestBuild(t *testing.T) {
	tests := []struct {
		name     string
		template string
		vars     map[string]string
		want     string
	}{
		{
			name:     "ban template",
			template: "banid {steamid} {name} {reason}",
			vars:     map[string]string{"steamid": "76561198000000001", "name": "Alice", "reason": "cheating"},
			want:     "banid 76561198000000001 Alice cheating",
		},
		{
			name:     "mute with time",
			template: "mute {steamid} {time} {reason}",
			vars:     map[string]string{"steamid": "76561198000000001", "time": "10m", "reason": "spam"},
			want:     "mute 76561198000000001 10m spam",
		},
		{
			name:     "say with text",
			template: "say {text}",
			vars:     map[string]string{"text": "hello world"},
			want:     "say hello world",
		},
		{
			name:     "unknown placeholder left as is",
			template: "kick {steamid} {unknown}",
			vars:     map[string]string{"steamid": "123"},
			want:     "kick 123 {unknown}",
		},
		{
			name:     "no vars returns template unchanged",
			template: "playerlist",
			vars:     nil,
			want:     "playerlist",
		},
		{
			name:     "empty value substitutes empty",
			template: "unmute {steamid}",
			vars:     map[string]string{"steamid": ""},
			want:     "unmute ",
		},
		{
			name:     "values with spaces are quoted",
			template: "banid {steamid} {name} {reason}",
			vars:     map[string]string{"steamid": "765", "name": "Bad Guy", "reason": "читы на флай"},
			want:     `banid 765 "Bad Guy" "читы на флай"`,
		},
		{
			name:     "placeholder already quoted in template is not double-quoted",
			template: `banid {steamid} "{name}" "{reason}"`,
			vars:     map[string]string{"steamid": "765", "name": "Bad Guy", "reason": "x"},
			want:     `banid 765 "Bad Guy" "x"`,
		},
		{
			name:     "quotes in player names cannot break out of the argument",
			template: "banid {steamid} {name} {reason}",
			vars:     map[string]string{"steamid": "765", "name": `a" "b`, "reason": "r"},
			want:     `banid 765 "a b" r`,
		},
		{
			name:     "line breaks cannot inject a second command",
			template: "kick {steamid} {reason}",
			vars:     map[string]string{"steamid": "765", "reason": "bye\nquit"},
			want:     `kick 765 "bye quit"`,
		},
		{
			name:     "text tail is passed verbatim apart from line breaks",
			template: "say {text}",
			vars:     map[string]string{"text": "say \"hi\"\r\nthere"},
			want:     `say say "hi" there`,
		},
		{
			name:     "braces in values are not re-expanded",
			template: "kick {steamid} {reason}",
			vars:     map[string]string{"steamid": "{reason}", "reason": "r"},
			want:     "kick {reason} r",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Build(tt.template, tt.vars); got != tt.want {
				t.Errorf("Build(%q, %v) = %q, want %q", tt.template, tt.vars, got, tt.want)
			}
		})
	}
}
