package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"
	"github.com/Silo-Server/silo-plugin-sdk/pkg/pluginsdk/manifest"
	"google.golang.org/protobuf/types/known/structpb"

	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/names"
	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/provider"
)

func Test(t *testing.T) {
	const visit = `{"id":"a1","title":"The Visit","external_id":"77","date":"2026-05-26","duration":1810,"description":"Plot.","image":"https://example.com/i.jpg",
"posters":{"large":"https://example.com/p.jpg"},"site":{"name":"Sample Studio","short_name":"samplestudio","network":{"name":"Sample Group"}},
"tags":[{"name":"Outdoor"}],"performers":[{"name":"J. Sample","parent":{"name":"Jane Sample","image":"https://example.com/j.jpg"}},{"name":"Jane Sample"}]}`
	const other = `{"id":"b2","title":"Another Day","date":"2026-05-27","site":{"name":"Sample Studio"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Query().Get("q") == "Sample Studio The Visit" {
			fmt.Fprintf(w, `{"data":[%s]}`, visit)
			return
		}
		fmt.Fprintf(w, `{"data":[%s,%s]}`, other, visit)
	}))
	defer srv.Close()
	b := newBackend(srv.URL, 0)
	s := &provider.Server{ID: "theporndb", Backend: b}
	search := func(q string) (*pluginv1.SearchMetadataResponse, error) {
		return s.Search(context.Background(), &pluginv1.SearchMetadataRequest{Query: q, ItemType: "movie"})
	}
	if _, err := search("Sample Studio - The Visit"); err == nil {
		t.Error("a missing key must be an error, not a missing title")
	}
	v, _ := structpb.NewStruct(map[string]any{"api_key": " secret "})
	if err := b.configure(context.Background(), []*pluginv1.ConfigEntry{{Key: "theporndb", Value: v}}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{
		"Sample Studio #77 - Renamed":           "a1", // the studio's number
		"Sample Studio #5 - The Visit":          "a1", // studio and title
		"Sample Studio - The Visit":             "a1",
		"samplestudio 26 05 26 jane sample":     "a1", // studio and date
		"Other Studio - The Visit":              "",
		"The Visit":                             "",
		"Jane #60123456789ab - Anything At All": "",
	} {
		r, err := search(q)
		if err != nil {
			t.Fatal(err)
		}
		got := ""
		if len(r.Results) > 0 && len(r.Results[0].TitleAliases) > 0 {
			got = r.Results[0].ProviderId
			if len(r.Results) < 2 {
				t.Errorf("%s: no runner-up", q)
			}
		}
		if got != want {
			t.Errorf("%s matched %q, want %q", q, got, want)
		}
	}
	m, err := s.GetMetadata(context.Background(), &pluginv1.GetMetadataRequest{ProviderId: "a1", ItemType: "movie"})
	i := m.GetItem()
	if err != nil || i.GetYear() != 2026 || i.Runtime != 30 || len(i.Studios) != 2 || len(i.People) != 1 || i.PosterPath != "https://example.com/p.jpg" ||
		i.BackdropPath != "https://example.com/i.jpg" || i.People[0].Name != "Jane Sample" || i.People[0].PhotoPath == "" {
		t.Fatalf("%v %v", i, err)
	}
	if _, err := manifest.LoadWithChecksum(manifestJSON, "0.1.1"); err != nil {
		t.Error(err)
	}
}

func TestPickPerformer(t *testing.T) {
	page := scene{ID: "p", Title: "Beach Day", Duration: 600, Site: &site{Name: "FansDB: Jane_sample (onlyfans)"}}
	credit := scene{ID: "c", Title: "Beach Day", Duration: 600, Site: &site{Name: "Else"}, Performers: []performer{{Name: "Jane Sample"}}}
	longer := scene{ID: "l", Title: "Beach Day", Duration: 900, Site: page.Site}
	stranger := scene{ID: "s", Title: "Beach Day", Site: &site{Name: "FansDB: Someone (onlyfans)"}}
	n := names.Parse("FansDB- Jane_sample (onlyfans) #01234567-89ab - Beach Day")
	for want, scenes := range map[string][]scene{
		"p": {stranger, page},
		"c": {stranger, credit},
		"":  {stranger, page, longer}, // which of the two is not known
	} {
		got := ""
		if s := pick(n, scenes); s != nil {
			got = s.ID
		}
		if got != want {
			t.Errorf("picked %q, want %q", got, want)
		}
	}
}
