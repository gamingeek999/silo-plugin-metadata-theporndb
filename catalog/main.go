// Command catalog writes index.json, the plugin catalog Silo reads, from the
// manifest and the binaries in dist/.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"os"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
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
	numberControls(manifest)
	readable(manifest)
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

// numberControls turns the names of form controls into numbers: Silo reads the
// catalog with encoding/json, which does not know the names.
func numberControls(v any) {
	switch v := v.(type) {
	case map[string]any:
		if name, ok := v["control"].(string); ok {
			n, ok := pluginv1.AdminFormControl_value[name]
			if !ok {
				log.Fatalf("no form control is called %s", name)
			}
			v["control"] = n
		}
		for _, x := range v {
			numberControls(x)
		}
	case []any:
		for _, x := range v {
			numberControls(x)
		}
	}
}

// readable stops the build if Silo could not decode the manifest.
func readable(manifest any) {
	raw, err := json.Marshal(manifest)
	check(err)
	check(json.Unmarshal(raw, new(pluginv1.PluginManifest)))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
