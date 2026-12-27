// Command catalog writes index.json, the plugin catalog Silo reads, from the
// manifest and the binaries in dist/.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"
)

const (
	name = "silo-plugin-metadata-theporndb"
	repo = "https://github.com/gamingeek999/" + name
)

func main() {
	raw, err := os.ReadFile("manifest.json")
	check(err)
	var manifest map[string]any
	check(json.Unmarshal(raw, &manifest))
	delete(manifest, "checksum") // differs per binary
	tag := "v" + manifest["version"].(string)
	binaries := map[string]any{}
	for _, arch := range []string{"amd64", "arm64"} {
		file := name + "-linux-" + arch
		data, err := os.ReadFile("dist/" + file)
		check(err)
		sum := sha256.Sum256(data)
		binaries["linux/"+arch] = map[string]string{
			"url":      repo + "/releases/download/" + tag + "/" + file,
			"checksum": hex.EncodeToString(sum[:]),
		}
	}
	out, err := json.MarshalIndent(map[string]any{"plugins": []any{map[string]any{
		"manifest": manifest, "repo_url": repo, "binaries": binaries, "tag": tag,
	}}}, "", "  ")
	check(err)
	check(os.WriteFile("index.json", append(out, '\n'), 0o644))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
