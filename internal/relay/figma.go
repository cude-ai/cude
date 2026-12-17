package relay

import (
	"context"
	"errors"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Each file takes one metadata request. Bound the work in a synchronous refresh.
const maxFigmaFiles = 10

var figmaKey = regexp.MustCompile("^[a-zA-Z0-9_-]{1,128}$")
var invalidFigmaFile = errors.New("Enter a valid Figma file link.")

func (b *integrationStore) figmaMetadata(ctx context.Context, access, key, id string) (Resource, error) {
	if !figmaKey.MatchString(key) {
		return Resource{}, invalidFigmaFile
	}
	// Never follow a pasted URL or retain editor links, user details or thumbnails.
	var response struct {
		File struct {
			Name    string
			Folder  string `json:"folder_name"`
			Project string `json:"project_name"`
		}
	}
	endpoint := b.settings["figma"].api + "/files/" + key + "/meta"
	if _, err := b.call(ctx, endpoint, access, "", "", &response); err != nil {
		return Resource{}, err
	}
	name := strings.TrimSpace(response.File.Name)
	folder := strings.TrimSpace(response.File.Folder)
	if folder == "" {
		folder = strings.TrimSpace(response.File.Project)
	}
	if folder == "" {
		folder = "No folder"
	}
	if !validText(name, 499) || !validText(folder, 499) {
		return Resource{}, providerFailure
	}
	return Resource{ID: id, Group: folder, Name: name}, nil
}

func (b *integrationStore) figmaFiles(ctx context.Context, x connection) ([]Resource, bool, error) {
	rows := make([]Resource, 0, len(x.Resources))
	if len(x.Resources) > maxFigmaFiles || len(x.FigmaKeys) != len(x.Resources) {
		return nil, false, invalidConnection
	}
	for _, old := range x.Resources {
		row, err := b.figmaMetadata(ctx, x.Auth.Access, x.FigmaKeys[old.ID], old.ID)
		if err != nil {
			return nil, false, err
		}
		rows = append(rows, row)
	}
	return rows, false, nil
}

func (b *integrationStore) addFigmaFile(ctx context.Context, x connection, key string) error {
	if !figmaKey.MatchString(key) {
		return invalidFigmaFile
	}
	for _, pending := range x.FigmaKeys {
		if key == pending {
			return errors.New("This file is already listed. Select it below.")
		}
	}
	if len(x.Resources) >= maxFigmaFiles {
		return errors.New("Remove a file before adding another. This connection holds up to 10 files.")
	}
	x, err := b.renew(ctx, "figma", x)
	if err != nil {
		return err
	}
	// Project grants refer only to a local opaque ID. Re-adding a file creates a new identity.
	row, err := b.figmaMetadata(ctx, x.Auth.Access, key, token(16))
	if err != nil {
		return err
	}
	x.FigmaKeys = maps.Clone(x.FigmaKeys)
	if x.FigmaKeys == nil {
		x.FigmaKeys = make(map[string]string)
	}
	x.FigmaKeys[row.ID] = key
	if len(x.Resources) == 0 {
		x.Checked = time.Now().UTC()
	}
	x.Resources = append([]Resource{row}, x.Resources...)
	return b.put("figma", x, true)
}

// A removed or inaccessible file can be forgotten even when the last refresh failed.
func (b *integrationStore) removeFigmaFile(x connection, id string) error {
	if _, ok := x.FigmaKeys[id]; !ok {
		return changed
	}
	x.FigmaKeys = maps.Clone(x.FigmaKeys)
	delete(x.FigmaKeys, id)
	x.Resources = slices.DeleteFunc(slices.Clone(x.Resources), func(r Resource) bool { return r.ID == id })
	x.Selected = slices.DeleteFunc(slices.Clone(x.Selected), func(k string) bool { return k == id })
	return b.put("figma", x, true)
}
