package library

import (
	"context"
	"mime"
	"net/url"
	"path/filepath"
	"strings"
)

func (s *Service) GetAsset(ctx context.Context, novelID string, assetPath string) (*AssetResponse, error) {
	_ = ctx
	normalized := normalizeAssetPath(assetPath)
	if normalized == "" || !strings.HasPrefix(normalized, "assets/") {
		return nil, nil
	}
	work, ok, err := s.FindWork(novelID)
	if err != nil || !ok || strings.TrimSpace(work.Directory) == "" {
		return nil, err
	}
	workRoot, _, found, err := safeExistingDirUnder(s.rootDir, work.Directory)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	filePath, _, found, err := safeExistingFileUnder(workRoot, normalized)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	mediaType := mime.TypeByExtension(filepath.Ext(filePath))
	if mediaType == "" {
		mediaType = "application/octet-stream"
	}
	return &AssetResponse{FilePath: filePath, MediaType: mediaType}, nil
}

// GetEpisodeAsset resolves a local image referenced by the requested episode.
func (s *Service) GetEpisodeAsset(ctx context.Context, novelID, episodeIndex, imageURL string) (*AssetResponse, error) {
	parsed, err := url.ParseRequestURI(imageURL)
	if err != nil || parsed.IsAbs() || parsed.RawQuery != "" || parsed.ForceQuery {
		return nil, nil
	}
	prefix := "/api/library/novels/" + novelID + "/assets/"
	assetPath, ok := strings.CutPrefix(parsed.Path, prefix)
	if !ok || assetPath != normalizeAssetPath(assetPath) || !strings.HasPrefix(assetPath, "assets/") {
		return nil, nil
	}
	episode, err := s.GetEpisode(ctx, novelID, episodeIndex)
	if err != nil || episode == nil {
		return nil, err
	}
	if !hasReaderImage(parseReaderHTMLFragment(episode.HTML), prefix+encodeAssetPath(assetPath)) {
		return nil, nil
	}
	return s.GetAsset(ctx, novelID, assetPath)
}

func hasReaderImage(nodes []*readerHTMLNode, src string) bool {
	for _, node := range nodes {
		if (node.name == "img" && readerNodeAttr(node, "src") == src) || hasReaderImage(node.children, src) {
			return true
		}
	}
	return false
}
