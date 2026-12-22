package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/steipete/sag/internal/tts"
)

const (
	voiceCacheTTL         = 24 * time.Hour
	voiceCacheDirName     = "sag"
	voiceCacheFileName    = "voices.json"
	voiceFetchConcurrency = 4
)

type voiceCache struct {
	Version int                    `json:"version"`
	Voices  map[string]cachedVoice `json:"voices"`
}

type cachedVoice struct {
	Voice     tts.Voice `json:"voice"`
	UpdatedAt time.Time `json:"updated_at"`
}

func newVoiceCache() *voiceCache {
	return &voiceCache{
		Version: 1,
		Voices:  map[string]cachedVoice{},
	}
}

func voiceCachePath() (string, error) {
	dir, err := os.UserCacheDir()
	if err != nil || dir == "" {
		home, homeErr := os.UserHomeDir()
		if homeErr != nil || home == "" {
			return "", errors.New("no cache directory available")
		}
		dir = filepath.Join(home, ".cache")
	}
	return filepath.Join(dir, voiceCacheDirName, voiceCacheFileName), nil
}

func loadVoiceCache(path string) (*voiceCache, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return newVoiceCache(), nil
		}
		return nil, err
	}
	cache := newVoiceCache()
	if err := json.Unmarshal(data, cache); err != nil {
		return newVoiceCache(), nil
	}
	if cache.Voices == nil {
		cache.Voices = map[string]cachedVoice{}
	}
	return cache, nil
}

func saveVoiceCache(path string, cache *voiceCache) error {
	if cache == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cache, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func hydrateVoices(ctx context.Context, client tts.VoiceCatalog, voices []tts.Voice, cache *voiceCache, missingPreviews map[string]bool) ([]tts.Voice, int) {
	if cache == nil {
		cache = newVoiceCache()
	}

	results := slices.Clone(voices)
	fetched := make([]bool, len(voices))
	now := time.Now()
	var metaCount int
	var wg sync.WaitGroup
	sem := make(chan struct{}, voiceFetchConcurrency)

	for i, v := range voices {
		if v.VoiceID == "" {
			continue
		}
		if cached, ok := cache.Voices[v.VoiceID]; ok && now.Sub(cached.UpdatedAt) < voiceCacheTTL {
			results[i] = mergeVoice(v, cached.Voice)
			if missingPreviews != nil && strings.TrimSpace(results[i].PreviewURL) == "" {
				missingPreviews[v.VoiceID] = true
			}
			metaCount++
			continue
		}

		if ctx.Err() != nil {
			continue
		}
		select {
		case sem <- struct{}{}:
		case <-ctx.Done():
			continue
		}
		wg.Go(func() {
			defer func() { <-sem }()
			if details, err := client.GetVoice(ctx, v.VoiceID); err == nil {
				results[i] = mergeVoice(v, details)
				fetched[i] = true
			}
		})
	}
	wg.Wait()

	// Workers own individual rows. Update the shared cache only after all reads finish.
	for i, fresh := range fetched {
		if fresh {
			cache.Voices[voices[i].VoiceID] = cachedVoice{Voice: results[i], UpdatedAt: now}
			metaCount++
		}
	}
	return results, metaCount
}

func mergeVoice(base tts.Voice, details tts.Voice) tts.Voice {
	merged := base
	if details.VoiceID != "" {
		merged.VoiceID = details.VoiceID
	}
	if details.Name != "" {
		merged.Name = details.Name
	}
	if details.Category != "" {
		merged.Category = details.Category
	}
	if details.Description != "" {
		merged.Description = details.Description
	}
	if len(details.Labels) > 0 {
		merged.Labels = make(map[string]string, len(base.Labels)+len(details.Labels))
		maps.Copy(merged.Labels, base.Labels)
		maps.Copy(merged.Labels, details.Labels)
	}
	if details.PreviewURL != "" {
		merged.PreviewURL = details.PreviewURL
	}
	return merged
}
