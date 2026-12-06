// Package command expands command templates by substituting named
// placeholders. Templates come from config (see config.Commands) and use
// placeholders such as {steamid}, {time}, {reason}, {name} and {text}.
package command

import "strings"

// TextKey is the free-form tail placeholder (e.g. "say {text}"): the server
// reads the rest of the line verbatim, so its value is never quoted.
const TextKey = "text"

// Build replaces every {key} placeholder in template with the matching value
// from vars. Placeholders with no matching key are left untouched.
//
// Values are often player-controlled (names) or typed by the operator
// (reasons), so they are made safe to splice into a console line: line breaks
// and tabs become spaces, and double quotes are dropped. A value containing a
// space is wrapped in double quotes so the server reads it as one argument,
// unless the template already quotes the placeholder ("{name}") or it is
// {text}.
func Build(template string, vars map[string]string) string {
	if len(vars) == 0 {
		return template
	}
	var b strings.Builder
	for i := 0; i < len(template); {
		if template[i] == '{' {
			if end := strings.IndexByte(template[i:], '}'); end > 0 {
				key := template[i+1 : i+end]
				if v, ok := vars[key]; ok {
					quotedInTemplate := i > 0 && template[i-1] == '"'
					b.WriteString(format(key, v, quotedInTemplate))
					i += end + 1
					continue
				}
			}
		}
		b.WriteByte(template[i])
		i++
	}
	return b.String()
}

var lineBreaks = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

func format(key, v string, quotedInTemplate bool) string {
	v = lineBreaks.Replace(v)
	if key == TextKey {
		return v
	}
	v = strings.ReplaceAll(v, `"`, "")
	if !quotedInTemplate && strings.Contains(v, " ") {
		return `"` + v + `"`
	}
	return v
}
