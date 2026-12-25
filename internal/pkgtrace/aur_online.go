package pkgtrace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const aurInfoURL = "https://aur.archlinux.org/rpc/v5/info"

var aurClient = &http.Client{
	Timeout: 4 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	},
}

func aurOnline(ctx context.Context, e *envelope, packages []*Package, matchName bool) {
	if err := matchAURCatalog(ctx, aurClient, aurInfoURL, packages, matchName); err != nil {
		warn(e, "AUR catalog check incomplete: "+err.Error())
	}
}

func matchAURCatalog(ctx context.Context, client *http.Client, endpoint string, packages []*Package, matchName bool) error {
	foreign := []*Package{}
	for _, p := range packages {
		if p.Manager == "pacman" && str(p.Source) == "foreign" && str(p.Version) != "" {
			foreign = append(foreign, p)
		}
	}
	for start := 0; start < len(foreign); start += 50 {
		batch := foreign[start:min(start+50, len(foreign))]
		names := url.Values{}
		for _, p := range batch {
			names.Add("arg[]", p.Name)
		}
		versions, err := aurCatalogVersions(ctx, client, endpoint, names)
		if err != nil {
			return err
		}
		for _, p := range batch {
			if versions[p.Name] == str(p.Version) {
				p.Source, p.Origin, p.Confidence = ptr("AUR"), ptr("AUR"), "inferred"
				p.Evidence = append(p.Evidence, "installed name and version match the online AUR catalog")
			} else if available := versions[p.Name]; available != "" {
				p.Evidence = append(p.Evidence, "listed by name in the online AUR catalog at version "+available)
				if matchName {
					p.Source, p.Origin, p.Confidence = ptr("AUR"), ptr("AUR"), "unknown"
				}
			}
		}
	}
	return nil
}

func aurCatalogVersions(ctx context.Context, client *http.Client, endpoint string, names url.Values) (map[string]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint+"?"+names.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "pkgtrace/"+buildVersion())
	response, err := client.Do(req)
	if err != nil {
		var requestError *url.Error
		if errors.As(err, &requestError) {
			// Avoid echoing the request URL, which contains local package names.
			return nil, requestError.Err
		}
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", response.StatusCode)
	}

	var body struct {
		Type        string
		ResultCount int
		Results     []struct{ Name, Version string }
	}
	const responseLimit = 2 << 20
	data, err := io.ReadAll(io.LimitReader(response.Body, responseLimit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > responseLimit || json.Unmarshal(data, &body) != nil ||
		body.Type != "multiinfo" || body.ResultCount != len(body.Results) {
		return nil, fmt.Errorf("unexpected AUR response")
	}
	versions := map[string]string{}
	for _, p := range body.Results {
		versions[p.Name] = p.Version
	}
	return versions, nil
}
