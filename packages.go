package stash

import (
	"context"
	"encoding/json"
	"fmt"
)

// PackageType selects which of Stash's two package managers a call talks to.
type PackageType string

// PackageType values.
const (
	PackagePlugin  PackageType = "Plugin"
	PackageScraper PackageType = "Scraper"
)

// PackageSource is one index a package manager installs from.
type PackageSource struct {
	Name string `json:"name"`
	// URL is also the sourceURL a [PackageSpec] carries.
	URL       string `json:"url"`
	LocalPath string `json:"local_path"`
}

// Package is one entry in a package index, or one thing installed.
type Package struct {
	ID        string `json:"package_id"`
	Name      string `json:"name"`
	Version   string `json:"version"`
	Date      string `json:"date"`
	SourceURL string `json:"sourceURL"`
	// Requires names packages this one needs; Stash does not install them.
	Requires []Package      `json:"requires"`
	Metadata map[string]any `json:"metadata"`
}

// Description returns the package's description, or "".
func (p Package) Description() string {
	if s, ok := p.Metadata["description"].(string); ok {
		return s
	}
	return ""
}

// Spec returns the [PackageSpec] naming this package.
func (p Package) Spec() PackageSpec {
	return PackageSpec{ID: p.ID, SourceURL: p.SourceURL}
}

// PackageSpec names one package; both fields are required.
type PackageSpec struct {
	ID        string `json:"id"`
	SourceURL string `json:"sourceURL"`
}

const packageFields = `package_id name version date sourceURL metadata requires { package_id }`

// PackageSources returns the indexes the server installs from.
func (c *Client) PackageSources(ctx context.Context, t PackageType) ([]PackageSource, error) {
	field := "pluginPackageSources"
	if t == PackageScraper {
		field = "scraperPackageSources"
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `{ configuration { general { ` + field + ` { name url local_path } } } }`,
	})
	if err != nil {
		return nil, fmt.Errorf("stash: reading package sources: %w", err)
	}
	var result struct {
		Configuration struct {
			General map[string][]PackageSource `json:"general"`
		} `json:"configuration"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding package sources: %w", err)
	}
	return result.Configuration.General[field], nil
}

// InstalledPackages returns what is installed.
func (c *Client) InstalledPackages(ctx context.Context, t PackageType) ([]Package, error) {
	return c.packages(ctx, "installedPackages",
		`query($type: PackageType!) { installedPackages(type: $type) {`+packageFields+`} }`,
		map[string]any{"type": string(t)})
}

// AvailablePackages returns what the index at sourceURL offers; the server
// fetches it.
func (c *Client) AvailablePackages(ctx context.Context, t PackageType, sourceURL string) ([]Package, error) {
	return c.packages(ctx, "availablePackages",
		`query($type: PackageType!, $source: String!) { availablePackages(type: $type, source: $source) {`+packageFields+`} }`,
		map[string]any{"type": string(t), "source": sourceURL})
}

func (c *Client) packages(ctx context.Context, field, query string, vars map[string]any) ([]Package, error) {
	data, err := c.do(ctx, graphqlRequest{Query: query, Variables: vars})
	if err != nil {
		return nil, fmt.Errorf("stash: reading %s: %w", field, err)
	}
	var result map[string][]Package
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("stash: decoding %s: %w", field, err)
	}
	return result[field], nil
}

// InstallPackages installs or reinstalls packages and returns the job id.
func (c *Client) InstallPackages(ctx context.Context, t PackageType, specs ...PackageSpec) (jobID string, err error) {
	return c.packageJob(ctx, "installPackages", t, specs)
}

// UninstallPackages removes packages and returns the job id.
func (c *Client) UninstallPackages(ctx context.Context, t PackageType, specs ...PackageSpec) (jobID string, err error) {
	return c.packageJob(ctx, "uninstallPackages", t, specs)
}

// UpdatePackages updates packages, or every installed one of that type when
// no spec is given, and returns the job id.
func (c *Client) UpdatePackages(ctx context.Context, t PackageType, specs ...PackageSpec) (jobID string, err error) {
	return c.packageJob(ctx, "updatePackages", t, specs)
}

func (c *Client) packageJob(ctx context.Context, mutation string, t PackageType, specs []PackageSpec) (string, error) {
	// Only updatePackages reads an empty list as "everything".
	if len(specs) == 0 && mutation != "updatePackages" {
		return "", fmt.Errorf("stash: %s: no packages given", mutation)
	}
	for _, s := range specs {
		if s.ID == "" || s.SourceURL == "" {
			// Stash matches on both; a spec missing either matches nothing.
			return "", fmt.Errorf("stash: %s: package spec needs both an id and a sourceURL, got %+v", mutation, s)
		}
	}
	list := "[PackageSpecInput!]!"
	if mutation == "updatePackages" {
		list = "[PackageSpecInput!]"
	}
	data, err := c.do(ctx, graphqlRequest{
		Query: `mutation($type: PackageType!, $packages: ` + list + `) { ` +
			mutation + `(type: $type, packages: $packages) }`,
		Variables: map[string]any{"type": string(t), "packages": specs},
	})
	if err != nil {
		return "", fmt.Errorf("stash: %s: %w", mutation, err)
	}
	var result map[string]string
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("stash: decoding %s job id: %w", mutation, err)
	}
	return result[mutation], nil
}
