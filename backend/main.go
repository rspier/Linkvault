package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"cloud.google.com/go/firestore"
	firebase "firebase.google.com/go/v4"
	"google.golang.org/api/iterator"
	"google.golang.org/genai"
)

var firebaseApp *firebase.App
var dbInstance Database
var verifyTokenFunc = verifyToken

type BackupTokenInfo struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	CreatedAt  time.Time  `json:"created_at"`
	LastUsedAt *time.Time `json:"last_used_at,omitempty"`
}

type LinkInfo struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Star        string   `json:"star"`
	Notes       string   `json:"notes,omitempty"`
	CreatedAt   string   `json:"created_at"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
	Favicon     string   `json:"favicon,omitempty"`
}

type Database interface {
	GetLinks(ctx context.Context, uid string, since *time.Time, limit int, pageToken string) ([]LinkInfo, string, error)
	SaveBackupToken(ctx context.Context, uid, tokenId, name, hash string) error
	ListBackupTokens(ctx context.Context, uid string) ([]BackupTokenInfo, error)
	DeleteBackupToken(ctx context.Context, uid, tokenId string) error
	ValidateToken(ctx context.Context, token string) (string, string, error)
	UpdateTokenLastUsed(ctx context.Context, uid, tokenId string, t time.Time) error
	SaveLink(ctx context.Context, uid string, link LinkInfo, checkDuplicate bool) error
	LinkExists(ctx context.Context, uid, url string) (bool, error)
	UpdateLink(ctx context.Context, uid, linkId string, updates []firestore.Update) error
}

type FirestoreDB struct {
	Client *firestore.Client
}

func (db *FirestoreDB) GetLinks(ctx context.Context, uid string, since *time.Time, limit int, pageToken string) ([]LinkInfo, string, error) {
	q := db.Client.Collection("users").Doc(uid).Collection("links").
		OrderBy("created_at", firestore.Asc).
		OrderBy(firestore.DocumentID, firestore.Asc)

	if since != nil {
		sinceStr := since.Format(time.RFC3339)
		q = q.Where("created_at", ">=", sinceStr)
	}

	if pageToken != "" {
		decodedBytes, err := base64.StdEncoding.DecodeString(pageToken)
		if err != nil {
			return nil, "", fmt.Errorf("invalid page token: %v", err)
		}
		var cursor struct {
			LastCreatedAt string `json:"last_created_at"`
			LastDocID     string `json:"last_doc_id"`
		}
		if err := json.Unmarshal(decodedBytes, &cursor); err != nil {
			return nil, "", fmt.Errorf("invalid page token format: %v", err)
		}
		q = q.StartAfter(cursor.LastCreatedAt, cursor.LastDocID)
	}

	q = q.Limit(limit)

	iter := q.Documents(ctx)
	defer iter.Stop()

	var links []LinkInfo
	var lastCreatedAt string
	var lastDocID string

	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, "", err
		}

		var data struct {
			URL         string   `firestore:"url"`
			Title       string   `firestore:"title"`
			Description string   `firestore:"description"`
			Tags        []string `firestore:"tags"`
			Star        string   `firestore:"star"`
			Notes       string   `firestore:"notes"`
			CreatedAt   string   `firestore:"created_at"`
			UpdatedAt   string   `firestore:"updated_at"`
		}
		if err := doc.DataTo(&data); err != nil {
			return nil, "", err
		}

		links = append(links, LinkInfo{
			ID:          doc.Ref.ID,
			URL:         data.URL,
			Title:       data.Title,
			Description: data.Description,
			Tags:        data.Tags,
			Star:        data.Star,
			Notes:       data.Notes,
			CreatedAt:   data.CreatedAt,
			UpdatedAt:   data.UpdatedAt,
		})

		lastCreatedAt = data.CreatedAt
		lastDocID = doc.Ref.ID
	}

	nextPageToken := ""
	if len(links) == limit {
		cursor := struct {
			LastCreatedAt string `json:"last_created_at"`
			LastDocID     string `json:"last_doc_id"`
		}{
			LastCreatedAt: lastCreatedAt,
			LastDocID:     lastDocID,
		}
		cursorBytes, err := json.Marshal(cursor)
		if err == nil {
			nextPageToken = base64.StdEncoding.EncodeToString(cursorBytes)
		}
	}

	return links, nextPageToken, nil
}

func (db *FirestoreDB) LinkExists(ctx context.Context, uid, url string) (bool, error) {
	iter := db.Client.Collection("users").Doc(uid).Collection("links").
		Where("url", "==", url).
		Limit(1).
		Documents(ctx)
	defer iter.Stop()

	if _, err := iter.Next(); err != iterator.Done {
		if err == nil {
			return true, nil
		}
		return false, err
	}
	return false, nil
}

func (db *FirestoreDB) SaveLink(ctx context.Context, uid string, link LinkInfo, checkDuplicate bool) error {
	if checkDuplicate {
		exists, err := db.LinkExists(ctx, uid, link.URL)
		if err != nil {
			return err
		}
		if exists {
			return fmt.Errorf("URL is already saved in your vault")
		}
	}

	_, _, err := db.Client.Collection("users").Doc(uid).Collection("links").Add(ctx, map[string]interface{}{
		"url":         link.URL,
		"title":       link.Title,
		"description": link.Description,
		"tags":        link.Tags,
		"notes":       link.Notes,
		"created_at":  link.CreatedAt,
		"star":        "none",
		"favicon":     link.Favicon,
	})
	return err
}

func (db *FirestoreDB) UpdateLink(ctx context.Context, uid, linkId string, updates []firestore.Update) error {
	if len(updates) == 0 {
		return nil
	}
	_, err := db.Client.Collection("users").Doc(uid).Collection("links").Doc(linkId).Update(ctx, updates)
	return err
}

func (db *FirestoreDB) ValidateToken(ctx context.Context, token string) (string, string, error) {
	if !strings.HasPrefix(token, "lv_pat_") {
		return "", "", fmt.Errorf("invalid token prefix")
	}

	trimmed := strings.TrimPrefix(token, "lv_pat_")
	parts := strings.Split(trimmed, ".")
	if len(parts) < 3 {
		return "", "", fmt.Errorf("invalid token format")
	}
	// parts: [encodedUid, tokenId, randomHex]
	encodedUid := parts[0]
	tokenId := parts[1]

	uidBytes, err := base64.RawURLEncoding.DecodeString(encodedUid)
	if err != nil {
		return "", "", fmt.Errorf("invalid encoded uid: %v", err)
	}
	uid := string(uidBytes)

	doc, err := db.Client.Collection("users").Doc(uid).Collection("backup_tokens").Doc(tokenId).Get(ctx)
	if err != nil {
		return "", "", err
	}

	var data struct {
		TokenHash string `firestore:"token_hash"`
	}
	if err := doc.DataTo(&data); err != nil {
		return "", "", err
	}

	expectedHash := hashToken(token)
	if data.TokenHash != expectedHash {
		return "", "", fmt.Errorf("invalid token hash")
	}

	return uid, tokenId, nil
}

func (db *FirestoreDB) SaveBackupToken(ctx context.Context, uid, tokenId, name, hash string) error {
	_, err := db.Client.Collection("users").Doc(uid).Collection("backup_tokens").Doc(tokenId).Set(ctx, map[string]interface{}{
		"name":       name,
		"token_hash": hash,
		"created_at": time.Now(),
	})
	return err
}

func (db *FirestoreDB) ListBackupTokens(ctx context.Context, uid string) ([]BackupTokenInfo, error) {
	iter := db.Client.Collection("users").Doc(uid).Collection("backup_tokens").Documents(ctx)
	defer iter.Stop()

	var tokens []BackupTokenInfo
	for {
		doc, err := iter.Next()
		if err == iterator.Done {
			break
		}
		if err != nil {
			return nil, err
		}

		var data struct {
			Name       string     `firestore:"name"`
			CreatedAt  time.Time  `firestore:"created_at"`
			LastUsedAt *time.Time `firestore:"last_used_at"`
		}
		if err := doc.DataTo(&data); err != nil {
			return nil, err
		}

		tokens = append(tokens, BackupTokenInfo{
			ID:         doc.Ref.ID,
			Name:       data.Name,
			CreatedAt:  data.CreatedAt,
			LastUsedAt: data.LastUsedAt,
		})
	}
	return tokens, nil
}

func (db *FirestoreDB) DeleteBackupToken(ctx context.Context, uid, tokenId string) error {
	_, err := db.Client.Collection("users").Doc(uid).Collection("backup_tokens").Doc(tokenId).Delete(ctx)
	return err
}

func (db *FirestoreDB) UpdateTokenLastUsed(ctx context.Context, uid, tokenId string, t time.Time) error {
	_, err := db.Client.Collection("users").Doc(uid).Collection("backup_tokens").Doc(tokenId).Update(ctx, []firestore.Update{
		{Path: "last_used_at", Value: t},
	})
	return err
}

func initFirebase() {
	ctx := context.Background()
	projectID := os.Getenv("VITE_FIREBASE_PROJECT_ID")
	if projectID == "" {
		projectID = os.Getenv("FIREBASE_PROJECT_ID")
	}

	var config *firebase.Config
	if projectID != "" {
		config = &firebase.Config{ProjectID: projectID}
		log.Printf("Initializing Firebase App with Project ID: %s", projectID)
	} else {
		log.Printf("Initializing Firebase App with default system credentials")
	}

	var err error
	firebaseApp, err = firebase.NewApp(ctx, config)
	if err != nil {
		log.Fatalf("Error initializing Firebase App: %v", err)
	}

	firestoreClient, err := firebaseApp.Firestore(ctx)
	if err != nil {
		log.Fatalf("Error initializing Firestore Client: %v", err)
	}
	dbInstance = &FirestoreDB{Client: firestoreClient}
}

func verifyToken(ctx context.Context, authHeader string) (string, error) {
	if authHeader == "" {
		return "", fmt.Errorf("no authorization header provided")
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return "", fmt.Errorf("invalid authorization header format (expected Bearer <token>)")
	}

	idToken := parts[1]

	client, err := firebaseApp.Auth(ctx)
	if err != nil {
		return "", fmt.Errorf("error getting firebase auth client: %v", err)
	}

	token, err := client.VerifyIDToken(ctx, idToken)
	if err != nil {
		return "", fmt.Errorf("error verifying id token: %v", err)
	}

	return token.UID, nil
}

func verifyTokenOrPAT(ctx context.Context, authHeader string) (string, bool, string, error) {
	if authHeader == "" {
		return "", false, "", fmt.Errorf("no authorization header provided")
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return "", false, "", fmt.Errorf("invalid authorization header format (expected Bearer <token>)")
	}

	token := parts[1]

	if strings.HasPrefix(token, "lv_pat_") {
		uid, tokenId, err := dbInstance.ValidateToken(ctx, token)
		if err != nil {
			return "", false, "", err
		}
		// Update last used asynchronously
		go func() {
			bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = dbInstance.UpdateTokenLastUsed(bgCtx, uid, tokenId, time.Now())
		}()
		return uid, true, tokenId, nil
	}

	uid, err := verifyToken(ctx, authHeader)
	if err != nil {
		return "", false, "", err
	}
	return uid, false, "", nil
}

type AnalyzeRequest struct {
	URL       string `json:"url"`
	Notes     string `json:"notes,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

type AnalyzeResponse struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	CreatedAt   string   `json:"created_at"`
	Favicon     string   `json:"favicon,omitempty"`
}

func fetchPageMetadata(ctx context.Context, targetURL string) (string, error) {
	// Create client with timeout
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, "GET", targetURL, nil)
	if err != nil {
		return "", err
	}

	// Use a standard browser User-Agent to avoid basic crawler blocks
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("bad status code: %d", resp.StatusCode)
	}

	// Limit reading to 1.5MB to support heavy pages like YouTube
	limitReader := io.LimitReader(resp.Body, 1536*1024)
	htmlContentBytes, err := io.ReadAll(limitReader)
	if err != nil {
		return "", err
	}
	htmlContent := string(htmlContentBytes)

	// Try to extract <head>...</head> content as it contains most metadata (title, og:description, etc.)
	lowerContent := strings.ToLower(htmlContent)
	headStart := strings.Index(lowerContent, "<head>")
	headEnd := strings.Index(lowerContent, "</head>")

	if headStart != -1 && headEnd != -1 && headEnd > headStart {
		return htmlContent[headStart : headEnd+7], nil
	}

	// If no head tag is found, fallback to the first 10KB of HTML body
	if len(htmlContent) > 10240 {
		return htmlContent[:10240], nil
	}
	return htmlContent, nil
}

func stripTags(html, tagName string) string {
	var sb strings.Builder
	sb.Grow(len(html))

	lowerHTML := strings.ToLower(html)
	startTag := "<" + tagName
	endTag := "</" + tagName + ">"

	idx := 0
	for {
		startIdx := strings.Index(lowerHTML[idx:], startTag)
		if startIdx == -1 {
			sb.WriteString(html[idx:])
			break
		}
		startPos := idx + startIdx
		sb.WriteString(html[idx:startPos])

		endIdx := strings.Index(lowerHTML[startPos:], endTag)
		if endIdx == -1 {
			idx = len(html)
			break
		}
		idx = startPos + endIdx + len(endTag)
	}
	return sb.String()
}

func extractMetaTags(html string) string {
	// Strip out scripts and styles to avoid noise and parsing issues
	html = stripTags(html, "script")
	html = stripTags(html, "style")

	var sb strings.Builder

	lowerHTML := strings.ToLower(html)
	titleStart := strings.Index(lowerHTML, "<title>")
	if titleStart != -1 {
		titleEnd := strings.Index(lowerHTML[titleStart:], "</title>")
		if titleEnd != -1 {
			titleText := html[titleStart+7 : titleStart+titleEnd]
			sb.WriteString(fmt.Sprintf("Title: %s\n", strings.TrimSpace(titleText)))
		}
	}

	idx := 0
	for {
		start := strings.Index(lowerHTML[idx:], "<meta")
		if start == -1 {
			break
		}
		startPos := idx + start
		end := strings.Index(html[startPos:], ">")
		if end == -1 {
			break
		}
		endPos := startPos + end + 1
		metaTag := html[startPos:endPos]
		idx = endPos

		lowerTag := strings.ToLower(metaTag)
		if strings.Contains(lowerTag, "title") ||
			strings.Contains(lowerTag, "description") ||
			strings.Contains(lowerTag, "keyword") ||
			strings.Contains(lowerTag, "og:") ||
			strings.Contains(lowerTag, "twitter:") {
			sb.WriteString(strings.TrimSpace(metaTag))
			sb.WriteString("\n")
		}
	}

	return sb.String()
}

func analyzeLinkHandler(w http.ResponseWriter, r *http.Request) {
	// CORS Headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()

	// 1. Verify User Authentication
	authHeader := r.Header.Get("Authorization")
	uid, isPAT, _, err := verifyTokenOrPAT(ctx, authHeader)
	if err != nil {
		log.Printf("Authentication failed: %v", err)
		http.Error(w, fmt.Sprintf("Unauthorized: %v", err), http.StatusUnauthorized)
		return
	}
	log.Printf("User %s authorized successfully (isPAT: %t)", uid, isPAT)

	// 2. Parse Request URL
	var req AnalyzeRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if req.URL == "" {
		http.Error(w, "Field 'url' is required", http.StatusBadRequest)
		return
	}

	// Early duplicate check to prevent unnecessary page scraping and Gemini API calls
	exists, err := dbInstance.LinkExists(ctx, uid, req.URL)
	if err != nil {
		log.Printf("Error checking link existence: %v", err)
		http.Error(w, "Internal database error", http.StatusInternalServerError)
		return
	}
	if exists {
		log.Printf("Aborting analyze: Link already exists in vault for user: %s", uid)
		http.Error(w, "URL is already saved in your vault", http.StatusConflict)
		return
	}

	// 3. Retrieve Gemini API Key
	apiKey := os.Getenv("GEMINI_API_KEY")
	if apiKey == "" {
		log.Printf("GEMINI_API_KEY not configured in environment")
		http.Error(w, "Gemini API Key is not configured on the server", http.StatusInternalServerError)
		return
	}

	// 4. Initialize Gemini client
	client, err := genai.NewClient(ctx, &genai.ClientConfig{
		APIKey:  apiKey,
		Backend: genai.BackendGeminiAPI,
	})
	if err != nil {
		log.Printf("Failed to create GenAI client: %v", err)
		http.Error(w, "Internal server error initializing AI client", http.StatusInternalServerError)
		return
	}

	// 5. Define schema for structured JSON output
	responseSchema := &genai.Schema{
		Type: genai.TypeObject,
		Properties: map[string]*genai.Schema{
			"title":       {Type: genai.TypeString, Description: "A concise, clear title for the link."},
			"description": {Type: genai.TypeString, Description: "A search-friendly, informative summary description (2-4 sentences)."},
			"tags": {
				Type: genai.TypeArray,
				Items: &genai.Schema{Type: genai.TypeString},
				Description: "3-5 relevant tags for categorization.",
			},
		},
		Required: []string{"title", "description", "tags"},
	}

	config := &genai.GenerateContentConfig{
		ResponseMIMEType: "application/json",
		ResponseSchema:   responseSchema,
	}

	var prompt string
	var resolvedByOEmbed bool

	if isYouTubeURL(req.URL) {
		log.Printf("YouTube URL detected. Attempting to fetch oEmbed metadata for: %s", req.URL)
		oEmbedData, oErr := fetchYouTubeOEmbed(ctx, req.URL)
		if oErr == nil {
			log.Printf("Successfully retrieved YouTube oEmbed metadata for URL: %s", req.URL)
			prompt = fmt.Sprintf("Analyze this YouTube video and generate metadata (concise title, search-friendly summary description of 2-4 sentences, tags) for a link-saving app.\nVideo URL: %s\nVideo Title: %s\nChannel Name: %s\nProvider: %s", req.URL, oEmbedData.Title, oEmbedData.AuthorName, oEmbedData.ProviderName)
			resolvedByOEmbed = true
		} else {
			log.Printf("Warning: Failed to fetch YouTube oEmbed: %v. Falling back to page-scraping.", oErr)
		}
	}

	var pageContext string
	if !resolvedByOEmbed {
		// Try to fetch target webpage context
		var err error
		pageContext, err = fetchPageMetadata(ctx, req.URL)
		if err != nil {
			log.Printf("Warning: Failed to fetch metadata for URL %s: %v. Falling back to URL-only analysis.", req.URL, err)
			prompt = fmt.Sprintf("Analyze this URL and provide metadata (including a summary description of 2-4 sentences) for a link-saving app.\nURL: %s", req.URL)
		} else {
			extractedMeta := extractMetaTags(pageContext)
			log.Printf("Successfully retrieved and extracted HTML metadata for URL: %s", req.URL)
			prompt = fmt.Sprintf("Analyze this URL and the provided HTML metadata tags to generate metadata (including a summary description of 2-4 sentences) for a link-saving app.\nURL: %s\n\nExtracted HTML Metadata:\n%s", req.URL, extractedMeta)
		}
	}

	log.Printf("Sending request to Gemini model for URL: %s", req.URL)
	result, err := client.Models.GenerateContent(
		ctx,
		"gemini-2.5-flash-lite",
		genai.Text(prompt),
		config,
	)
	if err != nil {
		log.Printf("Failed to generate content from Gemini: %v", err)
		http.Error(w, fmt.Sprintf("Gemini analysis failed: %v", err), http.StatusInternalServerError)
		return
	}

	// 6. Decode AI response
	if len(result.Candidates) == 0 || len(result.Candidates[0].Content.Parts) == 0 {
		http.Error(w, "No content generated from Gemini model", http.StatusInternalServerError)
		return
	}

	rawJSON := result.Candidates[0].Content.Parts[0].Text

	var aiResult struct {
		Title       string   `json:"title"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	}

	if err := json.Unmarshal([]byte(rawJSON), &aiResult); err != nil {
		log.Printf("Failed to unmarshal Gemini output: %v. Raw text: %s", err, rawJSON)
		// Fallback metadata if json parsing fails
		aiResult.Title = req.URL
		aiResult.Tags = []string{}
	}

	// Fetch Favicon
	var faviconURL string
	if isYouTubeURL(req.URL) {
		faviconURL = "https://www.youtube.com/favicon.ico"
	} else if !resolvedByOEmbed && pageContext != "" {
		faviconURL = extractFaviconURL(req.URL, pageContext)
	} else {
		if u, err := url.Parse(req.URL); err == nil {
			faviconURL = fmt.Sprintf("%s://%s/favicon.ico", u.Scheme, u.Host)
		}
	}

	var faviconBase64 string
	if faviconURL != "" {
		faviconBase64 = fetchFaviconAsBase64(ctx, faviconURL)
	}

	createdAt := time.Now().Format(time.RFC3339)
	if req.CreatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339, req.CreatedAt); err == nil {
			createdAt = parsed.Format(time.RFC3339)
		} else if parsedDate, err := time.Parse("2006-01-02", req.CreatedAt); err == nil {
			createdAt = parsedDate.Format(time.RFC3339)
		}
	}

	resp := AnalyzeResponse{
		URL:         req.URL,
		Title:       aiResult.Title,
		Description: aiResult.Description,
		Tags:        aiResult.Tags,
		CreatedAt:   createdAt,
		Favicon:     faviconBase64,
	}

	if isPAT {
		log.Printf("Saving link directly to Firestore for user %s via PAT", uid)
		err = dbInstance.SaveLink(ctx, uid, LinkInfo{
			URL:         resp.URL,
			Title:       resp.Title,
			Description: resp.Description,
			Tags:        resp.Tags,
			Notes:       req.Notes,
			CreatedAt:   resp.CreatedAt,
			Favicon:     resp.Favicon,
		}, false)
		if err != nil {
			log.Printf("Failed to save link to Firestore via PAT: %v", err)
			http.Error(w, fmt.Sprintf("Failed to save link: %v", err), http.StatusInternalServerError)
			return
		}
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("Failed to write response: %v", err)
	}
}

type UpdateLinkRequest struct {
	ID          string    `json:"id"`
	Title       *string   `json:"title,omitempty"`
	Description *string   `json:"description,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	Notes       *string   `json:"notes,omitempty"`
	Star        *string   `json:"star,omitempty"`
	CreatedAt   *string   `json:"created_at,omitempty"`
}

func updateLinkHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "POST" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	authHeader := r.Header.Get("Authorization")
	uid, _, _, err := verifyTokenOrPAT(ctx, authHeader)
	if err != nil {
		log.Printf("Authentication failed: %v", err)
		http.Error(w, fmt.Sprintf("Unauthorized: %v", err), http.StatusUnauthorized)
		return
	}

	var req UpdateLinkRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid JSON body", http.StatusBadRequest)
		return
	}

	if req.ID == "" {
		http.Error(w, "Field 'id' is required", http.StatusBadRequest)
		return
	}

	var updates []firestore.Update

	if req.Title != nil {
		updates = append(updates, firestore.Update{Path: "title", Value: *req.Title})
	}
	if req.Description != nil {
		updates = append(updates, firestore.Update{Path: "description", Value: *req.Description})
	}
	if req.Tags != nil {
		updates = append(updates, firestore.Update{Path: "tags", Value: *req.Tags})
	}
	if req.Notes != nil {
		updates = append(updates, firestore.Update{Path: "notes", Value: *req.Notes})
	}
	if req.Star != nil {
		starVal := *req.Star
		if starVal != "starred" && starVal != "none" {
			http.Error(w, "Invalid 'star' value (expected 'starred' or 'none')", http.StatusBadRequest)
			return
		}
		updates = append(updates, firestore.Update{Path: "star", Value: starVal})
	}
	if req.CreatedAt != nil {
		createdAt := *req.CreatedAt
		if parsed, err := time.Parse(time.RFC3339, createdAt); err == nil {
			createdAt = parsed.Format(time.RFC3339)
		} else if parsedDate, err := time.Parse("2006-01-02", createdAt); err == nil {
			createdAt = parsedDate.Format(time.RFC3339)
		} else {
			http.Error(w, "Invalid 'created_at' format (expected YYYY-MM-DD or RFC3339)", http.StatusBadRequest)
			return
		}
		updates = append(updates, firestore.Update{Path: "created_at", Value: createdAt})
	}

	if len(updates) == 0 {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success", "message": "no changes requested"})
		return
	}

	err = dbInstance.UpdateLink(ctx, uid, req.ID, updates)
	if err != nil {
		log.Printf("Failed to update link: %v", err)
		http.Error(w, fmt.Sprintf("Database update failed: %v", err), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{"status": "success"})
}

func main() {
	initFirebase()

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	http.HandleFunc("/api/links", analyzeLinkHandler)
	http.HandleFunc("/api/links/update", updateLinkHandler)
	http.HandleFunc("/api/backup", backupHandler)
	http.HandleFunc("/api/prefs/backup-tokens", backupTokensHandler)

	log.Printf("Go server starting on port %s...", port)
	if err := http.ListenAndServe(":"+port, nil); err != nil {
		log.Fatalf("Failed to start Go server: %v", err)
	}
}

func hashToken(token string) string {
	h := sha256.New()
	h.Write([]byte(token))
	return hex.EncodeToString(h.Sum(nil))
}

func generateUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func generateRandomHex(length int) string {
	b := make([]byte, length)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func backupTokensHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	ctx := r.Context()
	authHeader := r.Header.Get("Authorization")
	uid, err := verifyTokenFunc(ctx, authHeader)
	if err != nil {
		log.Printf("Authentication failed: %v", err)
		http.Error(w, fmt.Sprintf("Unauthorized: %v", err), http.StatusUnauthorized)
		return
	}

	switch r.Method {
	case "GET":
		tokens, err := dbInstance.ListBackupTokens(ctx, uid)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to list tokens: %v", err), http.StatusInternalServerError)
			return
		}
		if tokens == nil {
			tokens = []BackupTokenInfo{}
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokens)

	case "POST":
		var body struct {
			Name string `json:"name"`
		}
		// If body is empty, we handle default name
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		if strings.TrimSpace(body.Name) == "" {
			body.Name = "Google Apps Script Backup"
		}

		tokenId := generateUUID()
		encodedUid := base64.RawURLEncoding.EncodeToString([]byte(uid))
		rawToken := fmt.Sprintf("lv_pat_%s.%s.%s", encodedUid, tokenId, generateRandomHex(16))
		hash := hashToken(rawToken)

		err := dbInstance.SaveBackupToken(ctx, uid, tokenId, body.Name, hash)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to save token: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{
			"id":    tokenId,
			"name":  body.Name,
			"token": rawToken,
		})

	case "DELETE":
		tokenId := r.URL.Query().Get("id")
		if tokenId == "" {
			http.Error(w, "Query parameter 'id' is required", http.StatusBadRequest)
			return
		}

		err := dbInstance.DeleteBackupToken(ctx, uid, tokenId)
		if err != nil {
			http.Error(w, fmt.Sprintf("Failed to delete token: %v", err), http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "success"})

	default:
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
	}
}

func backupHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

	if r.Method == "OPTIONS" {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != "GET" {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	ctx := r.Context()
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		http.Error(w, "Unauthorized: Authorization header missing", http.StatusUnauthorized)
		return
	}

	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		http.Error(w, "Unauthorized: Invalid authorization format", http.StatusUnauthorized)
		return
	}

	token := parts[1]
	uid, tokenId, err := dbInstance.ValidateToken(ctx, token)
	if err != nil {
		log.Printf("Token validation failed: %v", err)
		http.Error(w, "Unauthorized: Invalid backup token", http.StatusUnauthorized)
		return
	}

	go func() {
		bgCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = dbInstance.UpdateTokenLastUsed(bgCtx, uid, tokenId, time.Now())
	}()

	limit := 100
	if limitStr := r.URL.Query().Get("limit"); limitStr != "" {
		var l int
		if _, err := fmt.Sscanf(limitStr, "%d", &l); err == nil && l > 0 {
			limit = l
			if limit > 200 {
				limit = 200
			}
		}
	}

	var sinceTime *time.Time
	if sinceStr := r.URL.Query().Get("since"); sinceStr != "" {
		t, err := time.Parse(time.RFC3339, sinceStr)
		if err == nil {
			sinceTime = &t
		} else {
			http.Error(w, "Invalid 'since' timestamp format (expected RFC3339)", http.StatusBadRequest)
			return
		}
	}

	pageToken := r.URL.Query().Get("page_token")

	links, nextPageToken, err := dbInstance.GetLinks(ctx, uid, sinceTime, limit, pageToken)
	if err != nil {
		http.Error(w, fmt.Sprintf("Database query failed: %v", err), http.StatusInternalServerError)
		return
	}

	if links == nil {
		links = []LinkInfo{}
	}

	resp := map[string]interface{}{
		"links":           links,
		"next_page_token": nextPageToken,
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(resp); err != nil {
		log.Printf("Failed to write backup response: %v", err)
	}
}

type OEmbedResponse struct {
	Title        string `json:"title"`
	AuthorName   string `json:"author_name"`
	AuthorURL    string `json:"author_url"`
	Type         string `json:"type"`
	ProviderName string `json:"provider_name"`
}

func isYouTubeURL(targetURL string) bool {
	lower := strings.ToLower(targetURL)
	return strings.Contains(lower, "youtube.com") || strings.Contains(lower, "youtu.be")
}

func fetchYouTubeOEmbed(ctx context.Context, targetURL string) (*OEmbedResponse, error) {
	client := &http.Client{
		Timeout: 5 * time.Second,
	}

	oEmbedURL := fmt.Sprintf("https://www.youtube.com/oembed?url=%s&format=json", strings.ReplaceAll(targetURL, "&", "%26"))
	req, err := http.NewRequestWithContext(ctx, "GET", oEmbedURL, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("oEmbed returned status: %d", resp.StatusCode)
	}

	var oResp OEmbedResponse
	if err := json.NewDecoder(resp.Body).Decode(&oResp); err != nil {
		return nil, err
	}

	return &oResp, nil
}

func extractFaviconURL(pageURLStr string, html string) string {
	parsedURL, err := url.Parse(pageURLStr)
	if err != nil {
		return ""
	}

	lowerHTML := strings.ToLower(html)
	idx := 0
	var candidates []string

	for {
		start := strings.Index(lowerHTML[idx:], "<link")
		if start == -1 {
			break
		}
		startPos := idx + start
		end := strings.Index(html[startPos:], ">")
		if end == -1 {
			break
		}
		endPos := startPos + end + 1
		linkTag := html[startPos:endPos]
		idx = endPos

		lowerTag := strings.ToLower(linkTag)
		if strings.Contains(lowerTag, "rel=") && strings.Contains(lowerTag, "icon") {
			hrefVal := extractAttributeValue(linkTag, "href")
			if hrefVal != "" {
				candidates = append(candidates, hrefVal)
			}
		}
	}

	for _, cand := range candidates {
		resolved, err := parsedURL.Parse(cand)
		if err == nil {
			return resolved.String()
		}
	}

	fallbackURL := fmt.Sprintf("%s://%s/favicon.ico", parsedURL.Scheme, parsedURL.Host)
	return fallbackURL
}

func extractAttributeValue(tag, attrName string) string {
	lowerTag := strings.ToLower(tag)
	attrPattern := attrName + "="
	pos := strings.Index(lowerTag, attrPattern)
	if pos == -1 {
		return ""
	}

	startVal := pos + len(attrPattern)
	if startVal >= len(tag) {
		return ""
	}

	quote := tag[startVal]
	if quote == '"' || quote == '\'' {
		endQuote := strings.IndexByte(tag[startVal+1:], quote)
		if endQuote != -1 {
			return tag[startVal+1 : startVal+1+endQuote]
		}
	} else {
		endVal := strings.IndexAny(tag[startVal:], " >")
		if endVal != -1 {
			return tag[startVal : startVal+endVal]
		}
		return tag[startVal:]
	}
	return ""
}

func fetchFaviconAsBase64(ctx context.Context, faviconURL string) string {
	if faviconURL == "" {
		return ""
	}

	client := &http.Client{
		Timeout: 2 * time.Second,
	}

	req, err := http.NewRequestWithContext(ctx, "GET", faviconURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36")
	req.Header.Set("Accept", "image/*,*/*")

	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ""
	}

	contentType := resp.Header.Get("Content-Type")
	if contentType == "" || !strings.HasPrefix(contentType, "image/") {
		if strings.HasSuffix(strings.ToLower(faviconURL), ".ico") {
			contentType = "image/x-icon"
		} else if strings.HasSuffix(strings.ToLower(faviconURL), ".png") {
			contentType = "image/png"
		} else if strings.HasSuffix(strings.ToLower(faviconURL), ".svg") {
			contentType = "image/svg+xml"
		} else {
			contentType = "image/x-icon"
		}
	}

	limitReader := io.LimitReader(resp.Body, 50*1024)
	imgBytes, err := io.ReadAll(limitReader)
	if err != nil || len(imgBytes) == 0 {
		return ""
	}

	encoded := base64.StdEncoding.EncodeToString(imgBytes)
	return fmt.Sprintf("data:%s;base64,%s", contentType, encoded)
}

