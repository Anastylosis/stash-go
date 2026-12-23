package stash_test

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/Anastylosis/stash-go"
)

func Example() {
	ctx := context.Background()
	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey("your key"))

	if err := c.Ping(ctx); err != nil {
		log.Fatal(err)
	}
	scenes, total, err := c.FindScenes(ctx, stash.SceneFilter{}, 1, 25)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("read %d of %d scenes\n", len(scenes), total)
}

func ExampleClient_FindAllScenes() {
	ctx := context.Background()
	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey("your key"))

	scenes, err := c.FindAllScenes(ctx, stash.SceneFilter{StudioName: "Example"},
		func(fetched, total int) { fmt.Printf("\r%d/%d", fetched, total) })
	if err != nil {
		log.Fatal(err)
	}
	for _, s := range scenes {
		fmt.Println(s.Date, s.Title)
	}
}

// Fields left nil stay as they are; a pointer to "" empties one.
func ExampleClient_UpdateScene() {
	ctx := context.Background()
	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey("your key"))

	err := c.UpdateScene(ctx, stash.SceneUpdate{ID: "7", Title: new("Better Title")})
	if err != nil {
		log.Fatal(err)
	}
}

// Adding tags leaves the ones the scenes have.
func ExampleClient_AddSceneTags() {
	ctx := context.Background()
	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey("your key"))

	tag, err := c.EnsureTag(ctx, "example")
	if err != nil {
		log.Fatal(err)
	}
	if err := c.AddSceneTags(ctx, []string{tag}, "7", "8"); err != nil {
		log.Fatal(err)
	}
}

// Scans and other long work are jobs.
func ExampleClient_MetadataScan() {
	ctx := context.Background()
	c := stash.NewClient("http://localhost:9999", stash.WithAPIKey("your key"))

	id, err := c.MetadataScan(ctx, stash.ScanOptions{Paths: []string{"/media/new"}})
	if err != nil {
		log.Fatal(err)
	}
	for {
		job, found, err := c.FindJob(ctx, id)
		if err != nil {
			log.Fatal(err)
		}
		if !found || job.Status.Done() {
			break
		}
		time.Sleep(2 * time.Second)
	}
}
