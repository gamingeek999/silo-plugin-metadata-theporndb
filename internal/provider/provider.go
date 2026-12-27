// Package provider answers Silo's metadata requests from one site's records.
package provider

import (
	"context"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/structpb"

	pluginv1 "github.com/Silo-Server/silo-plugin-sdk/pkg/pluginproto/silo/plugin/v1"

	"github.com/gamingeek999/silo-plugin-metadata-theporndb/internal/names"
)

type Person struct{ Name, Kind, Photo string }

type Film struct {
	ID       string
	Title    string
	Overview string
	Date     string // YYYY-MM-DD
	Runtime  int    // minutes
	Genres   []string
	Studios  []string
	People   []Person
	Poster   string
	Backdrop string
}

func (f *Film) year() int32 {
	var y int32
	for i := 0; i < 4 && i < len(f.Date); i++ {
		y = y*10 + int32(f.Date[i]-'0')
	}
	return y
}

type Backend interface {
	// Find returns the film a file name stands for, or nil when unsure, and
	// what else the site's search returned.
	Find(ctx context.Context, name string) (match *Film, others []*Film, err error)
	// Get returns a film by ID, or nil. path is the video file, if known.
	Get(ctx context.Context, id, path string) (*Film, error)
}

type Server struct {
	pluginv1.UnimplementedMetadataProviderServer
	ID      string // the manifest's capability ID
	Backend Backend
}

// maxOthers bounds the runners-up shown in Silo's Identify dialog.
const maxOthers = 5

// A runner-up this close to the file name would tie with the match in Silo's
// scoring and make it reject both. These are re-uploads of the match.
const tooClose = 0.7

func isMovie(t string) bool {
	t = strings.ToLower(strings.TrimSpace(t))
	return t == "" || t == "movie" || t == "movies"
}

// failed marks an outage as temporary, so Silo tries the file again later.
func failed(err error) error {
	if s, ok := status.FromError(err); ok {
		return s.Err()
	}
	return status.Error(codes.Unavailable, err.Error())
}

func (s *Server) ids(id string) *structpb.Struct {
	return &structpb.Struct{Fields: map[string]*structpb.Value{s.ID: structpb.NewStringValue(id)}}
}

func (s *Server) result(f *Film, itemType string) *pluginv1.ProviderSearchResult {
	return &pluginv1.ProviderSearchResult{
		ProviderId: f.ID, ProviderIds: s.ids(f.ID), ItemType: itemType,
		Title: f.Title, Year: f.year(), Overview: f.Overview, ImageUrl: f.Poster,
	}
}

func (s *Server) Search(ctx context.Context, req *pluginv1.SearchMetadataRequest) (*pluginv1.SearchMetadataResponse, error) {
	resp := &pluginv1.SearchMetadataResponse{}
	if !isMovie(req.GetItemType()) {
		return resp, nil
	}
	if id := req.GetProviderIds().GetFields()[s.ID].GetStringValue(); id != "" {
		f, err := s.Backend.Get(ctx, id, "")
		if err != nil {
			return nil, failed(err)
		}
		if f != nil {
			resp.Results = append(resp.Results, s.result(f, req.GetItemType()))
			return resp, nil
		}
	}
	if strings.TrimSpace(req.GetQuery()) == "" {
		return resp, nil
	}
	match, others, err := s.Backend.Find(ctx, req.GetQuery())
	if err != nil {
		return nil, failed(err)
	}
	if match != nil {
		r := s.result(match, req.GetItemType())
		// The backend has established that this name is this film, so it is one
		// of the film's names. Silo compares titles and would otherwise stumble
		// over the "Studio #123 -" in front.
		r.TitleAliases = []*pluginv1.TitleAlias{{Title: req.GetQuery(), Kind: "alternate"}}
		resp.Results = append(resp.Results, r)
	}
	for _, f := range others {
		if len(resp.Results) > maxOthers {
			break
		}
		if match != nil && (f.ID == match.ID || max(names.Similarity(f.Title, req.GetQuery()), names.Similarity(f.Title, match.Title)) > tooClose) {
			continue
		}
		resp.Results = append(resp.Results, s.result(f, req.GetItemType()))
	}
	return resp, nil
}

func (s *Server) get(ctx context.Context, itemType, id string, ids *structpb.Struct, path string) (*Film, error) {
	if id == "" {
		id = ids.GetFields()[s.ID].GetStringValue()
	}
	if !isMovie(itemType) || id == "" {
		return nil, nil
	}
	f, err := s.Backend.Get(ctx, id, path)
	if err != nil {
		return nil, failed(err)
	}
	return f, nil
}

func (s *Server) GetMetadata(ctx context.Context, req *pluginv1.GetMetadataRequest) (*pluginv1.GetMetadataResponse, error) {
	f, err := s.get(ctx, req.GetItemType(), req.GetProviderId(), req.GetProviderIds(), req.GetFilePath())
	if err != nil || f == nil {
		return &pluginv1.GetMetadataResponse{}, err
	}
	item := &pluginv1.MetadataItem{
		ProviderId: f.ID, ProviderIds: s.ids(f.ID), ItemType: req.GetItemType(),
		Title: f.Title, Year: f.year(), ReleaseDate: f.Date, Overview: f.Overview, Runtime: int32(f.Runtime),
		Genres: f.Genres, Studios: f.Studios, ContentRating: "XXX",
		PosterPath: f.Poster, BackdropPath: f.Backdrop,
	}
	for i, p := range f.People {
		item.People = append(item.People, &pluginv1.PersonRecord{Name: p.Name, Kind: p.Kind, SortOrder: int32(i), PhotoPath: p.Photo})
	}
	return &pluginv1.GetMetadataResponse{Item: item}, nil
}

func (s *Server) GetImages(ctx context.Context, req *pluginv1.GetImagesRequest) (*pluginv1.GetImagesResponse, error) {
	resp := &pluginv1.GetImagesResponse{}
	f, err := s.get(ctx, req.GetItemType(), req.GetProviderId(), req.GetProviderIds(), "")
	if err != nil || f == nil {
		return resp, err
	}
	if f.Poster != "" {
		resp.Images = append(resp.Images, &pluginv1.ImageRecord{Kind: "poster", Url: f.Poster})
	}
	if f.Backdrop != "" {
		resp.Images = append(resp.Images, &pluginv1.ImageRecord{Kind: "backdrop", Url: f.Backdrop})
	}
	return resp, nil
}
