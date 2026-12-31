package importer

import (
	"archive/tar"
	"encoding/json"
	"io"
	"os"
)

// Script unpacks an archive from WriteArchive inside the container. It adds
// and replaces, but never deletes. It takes no input other than the archive,
// so nothing from the user's configuration is interpreted as shell code.
const Script = `
set -euo pipefail
umask 077
config=$CLAUDE_CONFIG_DIR
mkdir -p "$config"
work=$(mktemp -d "$HOME/.import.XXXXXX")
trap 'rm -rf "$work"' EXIT
tar -x --no-same-owner -C "$work"
if [ -d "$work/files" ]; then
  cp -R --remove-destination "$work/files/." "$config/"
fi
merge() {
  [ -f "$work/$1" ] || return 0
  if [ -s "$config/$2" ]; then cat "$config/$2"; else echo '{}'; fi >"$work/current"
  jq -s "$3" "$work/current" "$work/$1" >"$work/merged"
  mv -f "$work/merged" "$config/$2"
}
merge settings.json settings.json '.[0] as $a | .[1] as $b | $a + $b
  | if $b.permissions then .permissions = ($a.permissions // {}) + $b.permissions else . end'
merge mcp.json .claude.json '.[0] + {mcpServers: ((.[0].mcpServers // {}) + .[1])}'
`

// WriteArchive writes the plan's files and settings, and the chosen servers.
func (p *Plan) WriteArchive(w io.Writer, servers []Server) error {
	tw := tar.NewWriter(w)
	add := func(name string, mode int64, data []byte) error {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: mode, Size: int64(len(data))}); err != nil {
			return err
		}
		_, err := tw.Write(data)
		return err
	}
	for _, f := range p.Files {
		data, err := os.ReadFile(f.Src)
		if err != nil {
			return err
		}
		mode := int64(0o600)
		if f.Exec {
			mode = 0o700
		}
		if err := add("files/"+f.Dest, mode, data); err != nil {
			return err
		}
	}
	if len(p.Settings) > 0 {
		data, err := json.Marshal(p.Settings)
		if err != nil {
			return err
		}
		if err := add("settings.json", 0o600, data); err != nil {
			return err
		}
	}
	if len(servers) > 0 {
		m := map[string]json.RawMessage{}
		for _, s := range servers {
			m[s.Name] = s.Config
		}
		data, err := json.Marshal(m)
		if err != nil {
			return err
		}
		if err := add("mcp.json", 0o600, data); err != nil {
			return err
		}
	}
	return tw.Close()
}
