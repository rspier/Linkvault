package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
)

func TestStripTags(t *testing.T) {
	input := `<div>Hello <script>console.log("world")</script> World <style>body {}</style>!</div>`
	
	// Strip script
	res := stripTags(input, "script")
	if strings.Contains(res, "console.log") {
		t.Errorf("Expected script tag to be stripped, got: %s", res)
	}

	// Strip style
	res = stripTags(res, "style")
	if strings.Contains(res, "body {}") {
		t.Errorf("Expected style tag to be stripped, got: %s", res)
	}

	expected := `<div>Hello  World !</div>`
	if strings.TrimSpace(res) != strings.TrimSpace(expected) {
		t.Errorf("Expected clean text, got: %q", res)
	}
}

func TestExtractMetaTags(t *testing.T) {
	html := `
	<html>
	<head>
		<title>Test Page Title</title>
		<meta name="title" content="Test Page Title">
		<meta name="description" content="This is a test description.">
		<meta property="og:title" content="OG Page Title">
		<meta property="og:description" content="OG description.">
		<meta name="keywords" content="test, golang, linkvault">
		<script>
			// Fake tag to ignore
			var s = '<meta name="title" content="Fake Title">';
		</script>
		<style>
			.meta { display: none; }
		</style>
	</head>
	<body></body>
	</html>
	`

	extracted := extractMetaTags(html)

	if !strings.Contains(extracted, "Title: Test Page Title") {
		t.Errorf("Expected title, got: %s", extracted)
	}

	if !strings.Contains(extracted, `name="title" content="Test Page Title"`) {
		t.Errorf("Expected meta title tag, got: %s", extracted)
	}

	if !strings.Contains(extracted, `name="description" content="This is a test description."`) {
		t.Errorf("Expected meta description tag, got: %s", extracted)
	}

	if !strings.Contains(extracted, `property="og:title" content="OG Page Title"`) {
		t.Errorf("Expected og:title, got: %s", extracted)
	}

	if strings.Contains(extracted, "Fake Title") {
		t.Errorf("Should not extract fake meta tag from script: %s", extracted)
	}
}

func TestIsYouTubeURL(t *testing.T) {
	tests := []struct {
		url      string
		expected bool
	}{
		{"https://www.youtube.com/watch?v=NNOERTEh1Bo", true},
		{"https://youtu.be/NNOERTEh1Bo", true},
		{"https://m.youtube.com/watch?v=NNOERTEh1Bo", true},
		{"https://youtube.com/embed/NNOERTEh1Bo", true},
		{"https://google.com", false},
		{"https://github.com/youtube/youtube", false},
	}

	for _, tc := range tests {
		res := isYouTubeURL(tc.url)
		if res != tc.expected {
			t.Errorf("isYouTubeURL(%q) = %t; want %t", tc.url, res, tc.expected)
		}
	}
}

// Mock database support for unit tests
type MockBackupToken struct {
	Name       string
	TokenHash  string
	CreatedAt  time.Time
	LastUsedAt *time.Time
}

type MockDB struct {
	Links    map[string][]LinkInfo
	Tokens   map[string]map[string]*MockBackupToken
	LastUsed map[string]time.Time
}

func NewMockDB() *MockDB {
	return &MockDB{
		Links:    make(map[string][]LinkInfo),
		Tokens:   make(map[string]map[string]*MockBackupToken),
		LastUsed: make(map[string]time.Time),
	}
}

func (m *MockDB) GetLinks(ctx context.Context, uid string, since *time.Time, limit int, pageToken string) ([]LinkInfo, string, error) {
	allLinks := m.Links[uid]
	
	// Filter by since
	var filtered []LinkInfo
	for _, l := range allLinks {
		if since != nil {
			t, err := time.Parse(time.RFC3339, l.CreatedAt)
			if err != nil {
				continue
			}
			if t.Before(*since) {
				continue
			}
		}
		filtered = append(filtered, l)
	}

	// Sort by created_at ascending, then ID ascending
	for i := 0; i < len(filtered); i++ {
		for j := i + 1; j < len(filtered); j++ {
			if filtered[i].CreatedAt > filtered[j].CreatedAt || (filtered[i].CreatedAt == filtered[j].CreatedAt && filtered[i].ID > filtered[j].ID) {
				filtered[i], filtered[j] = filtered[j], filtered[i]
			}
		}
	}

	// Handle pageToken pagination cursor
	startIndex := 0
	if pageToken != "" {
		decodedBytes, err := base64.StdEncoding.DecodeString(pageToken)
		if err != nil {
			return nil, "", err
		}
		var cursor struct {
			LastCreatedAt string `json:"last_created_at"`
			LastDocID     string `json:"last_doc_id"`
		}
		if err := json.Unmarshal(decodedBytes, &cursor); err != nil {
			return nil, "", err
		}
		
		for idx, l := range filtered {
			if l.CreatedAt > cursor.LastCreatedAt || (l.CreatedAt == cursor.LastCreatedAt && l.ID > cursor.LastDocID) {
				startIndex = idx
				break
			}
			if idx == len(filtered)-1 {
				startIndex = len(filtered)
			}
		}
	}

	endIndex := startIndex + limit
	if endIndex > len(filtered) {
		endIndex = len(filtered)
	}

	sliced := filtered[startIndex:endIndex]

	nextPageToken := ""
	if endIndex < len(filtered) && len(sliced) == limit {
		lastL := sliced[len(sliced)-1]
		cursor := struct {
			LastCreatedAt string `json:"last_created_at"`
			LastDocID     string `json:"last_doc_id"`
		}{
			LastCreatedAt: lastL.CreatedAt,
			LastDocID:     lastL.ID,
		}
		cursorBytes, _ := json.Marshal(cursor)
		nextPageToken = base64.StdEncoding.EncodeToString(cursorBytes)
	}

	return sliced, nextPageToken, nil
}

func (m *MockDB) SaveBackupToken(ctx context.Context, uid, tokenId, name, hash string) error {
	if _, ok := m.Tokens[uid]; !ok {
		m.Tokens[uid] = make(map[string]*MockBackupToken)
	}
	m.Tokens[uid][tokenId] = &MockBackupToken{
		Name:      name,
		TokenHash: hash,
		CreatedAt: time.Now(),
	}
	return nil
}

func (m *MockDB) ListBackupTokens(ctx context.Context, uid string) ([]BackupTokenInfo, error) {
	var list []BackupTokenInfo
	for id, t := range m.Tokens[uid] {
		var lastUsed *time.Time
		if lu, ok := m.LastUsed[id]; ok {
			lastUsed = &lu
		}
		list = append(list, BackupTokenInfo{
			ID:         id,
			Name:       t.Name,
			CreatedAt:  t.CreatedAt,
			LastUsedAt: lastUsed,
		})
	}
	return list, nil
}

func (m *MockDB) DeleteBackupToken(ctx context.Context, uid, tokenId string) error {
	if userTokens, ok := m.Tokens[uid]; ok {
		delete(userTokens, tokenId)
	}
	return nil
}

func (m *MockDB) ValidateToken(ctx context.Context, token string) (string, string, error) {
	if !strings.HasPrefix(token, "lv_pat_") {
		return "", "", fmt.Errorf("invalid token prefix")
	}

	trimmed := strings.TrimPrefix(token, "lv_pat_")
	parts := strings.Split(trimmed, ".")
	if len(parts) < 3 {
		return "", "", fmt.Errorf("invalid token format")
	}
	encodedUid := parts[0]
	tokenId := parts[1]

	uidBytes, err := base64.RawURLEncoding.DecodeString(encodedUid)
	if err != nil {
		return "", "", fmt.Errorf("invalid encoded uid: %v", err)
	}
	uid := string(uidBytes)

	userTokens, ok := m.Tokens[uid]
	if !ok {
		return "", "", fmt.Errorf("user not found")
	}

	tok, ok := userTokens[tokenId]
	if !ok {
		return "", "", fmt.Errorf("token not found")
	}

	expectedHash := hashToken(token)
	if tok.TokenHash != expectedHash {
		return "", "", fmt.Errorf("invalid token hash")
	}

	return uid, tokenId, nil
}

func (m *MockDB) UpdateTokenLastUsed(ctx context.Context, uid, tokenId string, t time.Time) error {
	m.LastUsed[tokenId] = t
	return nil
}

func (m *MockDB) SaveLink(ctx context.Context, uid string, link LinkInfo, checkDuplicate bool) error {
	if checkDuplicate {
		exists, _ := m.LinkExists(ctx, uid, link.URL)
		if exists {
			return fmt.Errorf("URL is already saved in your vault")
		}
	}
	m.Links[uid] = append(m.Links[uid], link)
	return nil
}

func (m *MockDB) LinkExists(ctx context.Context, uid, url string) (bool, error) {
	for _, l := range m.Links[uid] {
		if l.URL == url {
			return true, nil
		}
	}
	return false, nil
}

func (m *MockDB) UpdateLink(ctx context.Context, uid, linkId string, updates []firestore.Update) error {
	links := m.Links[uid]
	for idx, l := range links {
		if l.ID == linkId {
			// Apply updates
			for _, up := range updates {
				switch up.Path {
				case "title":
					l.Title = up.Value.(string)
				case "description":
					l.Description = up.Value.(string)
				case "notes":
					l.Notes = up.Value.(string)
				case "star":
					l.Star = up.Value.(string)
				case "created_at":
					l.CreatedAt = up.Value.(string)
				case "tags":
					l.Tags = up.Value.([]string)
				}
			}
			m.Links[uid][idx] = l
			return nil
		}
	}
	return fmt.Errorf("link not found")
}

func TestHashTokenAndUUID(t *testing.T) {
	token := "lv_pat_abcdef123456"
	h := hashToken(token)
	if len(h) != 64 {
		t.Errorf("Expected 64 char hex hash, got %d", len(h))
	}
	expectedHash := sha256.Sum256([]byte(token))
	if h != hex.EncodeToString(expectedHash[:]) {
		t.Errorf("Hash mismatch: got %s, want %s", h, hex.EncodeToString(expectedHash[:]))
	}

	uuid := generateUUID()
	if len(uuid) != 36 {
		t.Errorf("Expected UUID length 36, got %d (%s)", len(uuid), uuid)
	}

	randHex := generateRandomHex(16)
	if len(randHex) != 32 {
		t.Errorf("Expected random hex length 32, got %d (%s)", len(randHex), randHex)
	}
}

func TestBackupTokensHandler(t *testing.T) {
	mockDB := NewMockDB()
	dbInstance = mockDB
	
	verifyTokenFunc = func(ctx context.Context, authHeader string) (string, error) {
		if authHeader == "Bearer valid_id_token" {
			return "test_uid", nil
		}
		return "", fmt.Errorf("invalid token")
	}

	defer func() {
		verifyTokenFunc = verifyToken
	}()

	// 1. POST - Create Token
	reqBody := `{"name": "My Apps Script"}`
	req := httptest.NewRequest("POST", "/api/prefs/backup-tokens", strings.NewReader(reqBody))
	req.Header.Set("Authorization", "Bearer valid_id_token")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	backupTokensHandler(w, req)
	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("POST failed: got status %d", resp.StatusCode)
	}

	var postResp struct {
		ID    string `json:"id"`
		Name  string `json:"name"`
		Token string `json:"token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&postResp); err != nil {
		t.Fatalf("Failed to decode POST response: %v", err)
	}

	if postResp.Name != "My Apps Script" {
		t.Errorf("Expected name 'My Apps Script', got %q", postResp.Name)
	}
	if !strings.HasPrefix(postResp.Token, "lv_pat_") {
		t.Errorf("Expected token prefix 'lv_pat_', got %q", postResp.Token)
	}

	// 2. GET - List Tokens
	req = httptest.NewRequest("GET", "/api/prefs/backup-tokens", nil)
	req.Header.Set("Authorization", "Bearer valid_id_token")
	w = httptest.NewRecorder()

	backupTokensHandler(w, req)
	resp = w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("GET failed: got status %d", resp.StatusCode)
	}

	var getResp []BackupTokenInfo
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("Failed to decode GET response: %v", err)
	}

	if len(getResp) != 1 {
		t.Errorf("Expected 1 token, got %d", len(getResp))
	} else {
		if getResp[0].ID != postResp.ID {
			t.Errorf("Token ID mismatch: got %s, want %s", getResp[0].ID, postResp.ID)
		}
		if getResp[0].Name != "My Apps Script" {
			t.Errorf("Token Name mismatch: got %s, want My Apps Script", getResp[0].Name)
		}
	}

	// 3. DELETE - Delete Token
	req = httptest.NewRequest("DELETE", "/api/prefs/backup-tokens?id="+postResp.ID, nil)
	req.Header.Set("Authorization", "Bearer valid_id_token")
	w = httptest.NewRecorder()

	backupTokensHandler(w, req)
	resp = w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("DELETE failed: got status %d", resp.StatusCode)
	}

	var deleteResp map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&deleteResp); err != nil {
		t.Fatalf("Failed to decode DELETE response: %v", err)
	}
	if deleteResp["status"] != "success" {
		t.Errorf("Expected status 'success', got %q", deleteResp["status"])
	}

	tokensList, _ := mockDB.ListBackupTokens(context.Background(), "test_uid")
	if len(tokensList) != 0 {
		t.Errorf("Expected token to be deleted, but 1 token remains")
	}
}

func TestBackupHandler(t *testing.T) {
	mockDB := NewMockDB()
	dbInstance = mockDB

	uid := "test_backup_user"
	tokenId := "test_tok_id"
	encodedUid := base64.RawURLEncoding.EncodeToString([]byte(uid))
	rawToken := fmt.Sprintf("lv_pat_%s.%s.%s", encodedUid, tokenId, "1234567890abcdef")
	hash := hashToken(rawToken)
	
	_ = mockDB.SaveBackupToken(context.Background(), uid, tokenId, "Drive Script", hash)

	mockDB.Links[uid] = []LinkInfo{
		{ID: "link1", URL: "https://example.com/1", Title: "Example 1", CreatedAt: "2026-06-01T00:00:00Z"},
		{ID: "link2", URL: "https://example.com/2", Title: "Example 2", CreatedAt: "2026-06-02T00:00:00Z"},
		{ID: "link3", URL: "https://example.com/3", Title: "Example 3", CreatedAt: "2026-06-03T00:00:00Z"},
	}

	// Test 1: Unauthorized - No Header
	req := httptest.NewRequest("GET", "/api/backup", nil)
	w := httptest.NewRecorder()
	backupHandler(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("Expected unauthorized status for missing header, got %d", w.Result().StatusCode)
	}

	// Test 2: Unauthorized - Invalid Token
	req = httptest.NewRequest("GET", "/api/backup", nil)
	req.Header.Set("Authorization", "Bearer lv_pat_invalid_token")
	w = httptest.NewRecorder()
	backupHandler(w, req)
	if w.Result().StatusCode != http.StatusUnauthorized {
		t.Errorf("Expected unauthorized status for invalid token, got %d", w.Result().StatusCode)
	}

	// Test 3: Success - Retrieve all links
	req = httptest.NewRequest("GET", "/api/backup", nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	w = httptest.NewRecorder()
	backupHandler(w, req)
	resp := w.Result()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("Expected OK status, got %d", resp.StatusCode)
	}

	var backupResp struct {
		Links []LinkInfo `json:"links"`
		NextPageToken string `json:"next_page_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&backupResp); err != nil {
		t.Fatalf("Failed to decode backup response: %v", err)
	}

	if len(backupResp.Links) != 3 {
		t.Errorf("Expected 3 links, got %d", len(backupResp.Links))
	}
	if backupResp.NextPageToken != "" {
		t.Errorf("Expected empty next page token, got %q", backupResp.NextPageToken)
	}

	time.Sleep(10 * time.Millisecond)
	if _, ok := mockDB.LastUsed[tokenId]; !ok {
		t.Errorf("Expected last used timestamp to be updated on token %s", tokenId)
	}

	// Test 4: Success - Limit and Pagination
	req = httptest.NewRequest("GET", "/api/backup?limit=2", nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	w = httptest.NewRecorder()
	backupHandler(w, req)
	resp = w.Result()
	
	var page1Resp struct {
		Links []LinkInfo `json:"links"`
		NextPageToken string `json:"next_page_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&page1Resp)

	if len(page1Resp.Links) != 2 {
		t.Errorf("Expected page 1 to have 2 links, got %d", len(page1Resp.Links))
	}
	if page1Resp.NextPageToken == "" {
		t.Errorf("Expected next page token, got empty")
	}

	req = httptest.NewRequest("GET", "/api/backup?limit=2&page_token="+page1Resp.NextPageToken, nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	w = httptest.NewRecorder()
	backupHandler(w, req)
	resp = w.Result()

	var page2Resp struct {
		Links []LinkInfo `json:"links"`
		NextPageToken string `json:"next_page_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&page2Resp)

	if len(page2Resp.Links) != 1 {
		t.Errorf("Expected page 2 to have 1 link, got %d", len(page2Resp.Links))
	}
	if page2Resp.NextPageToken != "" {
		t.Errorf("Expected page 2 next page token to be empty, got %q", page2Resp.NextPageToken)
	}

	if page2Resp.Links[0].ID != "link3" {
		t.Errorf("Expected page 2 link to be 'link3', got %q", page2Resp.Links[0].ID)
	}

	// Test 5: Success - Since Filter
	req = httptest.NewRequest("GET", "/api/backup?since=2026-06-02T00:00:00Z", nil)
	req.Header.Set("Authorization", "Bearer "+rawToken)
	w = httptest.NewRecorder()
	backupHandler(w, req)
	resp = w.Result()

	var sinceResp struct {
		Links []LinkInfo `json:"links"`
		NextPageToken string `json:"next_page_token"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&sinceResp)

	if len(sinceResp.Links) != 2 {
		t.Errorf("Expected since query to return 2 links, got %d", len(sinceResp.Links))
	}
}
