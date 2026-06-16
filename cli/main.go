package main

import (
	"bufio"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"
	"time"
)

// Config holds command line tool settings
type Config struct {
	BackendURL     string
	Token          string
	ConfigFilePath string
}

// AnalyzeRequest matches the backend request body
type AnalyzeRequest struct {
	URL       string `json:"url"`
	Notes     string `json:"notes,omitempty"`
	CreatedAt string `json:"created_at,omitempty"`
}

// AnalyzeResponse matches the backend response schema
type AnalyzeResponse struct {
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	CreatedAt   string   `json:"created_at"`
}

// BackupLink represents a link returned by the backup endpoint
type BackupLink struct {
	ID          string   `json:"id"`
	URL         string   `json:"url"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	CreatedAt   string   `json:"created_at"`
}

// BackupResponse represents the backup API response
type BackupResponse struct {
	Links []BackupLink `json:"links"`
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	subcommand := os.Args[1]

	// Handle help commands directly before config loading (so you can view help without valid config)
	if subcommand == "help" || subcommand == "-h" || subcommand == "--help" || subcommand == "h" {
		printHelp()
		os.Exit(0)
	}

	// Load config/env
	config, err := loadConfig()
	if err != nil {
		fmt.Printf("Configuration Error: %v\n", err)
		os.Exit(1)
	}

	switch subcommand {
	case "add":
		handleAdd(config)
	case "list":
		handleList(config)
	case "update":
		handleUpdate(config)
	default:
		fmt.Printf("Unknown command: %s\n\n", subcommand)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Println("Usage: linkvault-cli <command> [options]")
	fmt.Println("\nCommands:")
	fmt.Println("  add <url>     Analyze and save a new URL")
	fmt.Println("  list          List your saved links")
	fmt.Println("  update <id>   Update fields of a saved link")
	fmt.Println("  help          Show detailed instructions and authentication setup")
}

func printHelp() {
	fmt.Println("==================================================")
	fmt.Println("               LINKVAULT CLI TOOL                 ")
	fmt.Println("==================================================")
	fmt.Println("\nUsage:")
	fmt.Println("  linkvault-cli <command> [options]")
	fmt.Println("\nCommands:")
	fmt.Println("  add <url>             Analyze the target URL and save it to your database")
	fmt.Println("    Options:")
	fmt.Println("      -n, -notes <text>  Attach personal notes to the link")
	fmt.Println("      -d, -date <date>   Manually set the creation date (RFC3339 format, or YYYY-MM-DD)")
	fmt.Println("      -api <url>         Override backend API URL (defaults to http://localhost:8080)")
	fmt.Println("\n  list                  List your saved links")
	fmt.Println("    Options:")
	fmt.Println("      -l, -limit <num>   Number of links to show (defaults to 20)")
	fmt.Println("      -f, -format <f>    Output format: table (default), csv, json")
	fmt.Println("      -api <url>         Override backend API URL")
	fmt.Println("\n  update <id>           Update fields of an existing link")
	fmt.Println("    Options:")
	fmt.Println("      -t, -title <text>        Update the title")
	fmt.Println("      -desc, -description <t>  Update the description")
	fmt.Println("      -tags <t1,t2,...>        Update the tags (comma-separated)")
	fmt.Println("      -n, -notes <text>        Update personal notes")
	fmt.Println("      -star <starred|none>     Update starred status")
	fmt.Println("      -d, -date <date>         Update creation date")
	fmt.Println("      -api <url>               Override backend API URL")
	fmt.Println("\n  help                  Display this help screen")
	fmt.Println("\n--------------------------------------------------")
	fmt.Println("              AUTHENTICATION SETUP                ")
	fmt.Println("--------------------------------------------------")
	fmt.Println("This CLI tool requires a Personal Access Token (PAT) to authorize")
	fmt.Println("requests with the LinkVault service.")
	fmt.Println("\n1. How to get a token:")
	fmt.Println("   - Open LinkVault in your web browser.")
	fmt.Println("   - Go to Preferences / Settings.")
	fmt.Println("   - Under 'Backup Tokens', generate a new token (starts with 'lv_pat_').")
	fmt.Println("\n2. How to configure the CLI:")
	fmt.Println("   Save the token using one of the following methods:")
	fmt.Println("   A) In your shell environment:")
	fmt.Println("      export LINKVAULT_TOKEN=\"lv_pat_xxxxxx\"")
	fmt.Println("   B) In a local '.env' file located in the directory where you run")
	fmt.Println("      the CLI (or any parent directory):")
	fmt.Println("      LINKVAULT_TOKEN=\"lv_pat_xxxxxx\"")
	fmt.Println("      LINKVAULT_API_URL=\"http://localhost:8080\"")
}

func handleAdd(config *Config) {
	addCmd := flag.NewFlagSet("add", flag.ExitOnError)
	notes := addCmd.String("notes", "", "Optional personal notes for the link")
	addCmd.StringVar(notes, "n", "", "Optional personal notes for the link (shorthand)")
	date := addCmd.String("date", "", "Manually set the creation date (RFC3339 format, or YYYY-MM-DD)")
	addCmd.StringVar(date, "d", "", "Manually set the creation date (shorthand)")
	backendURLFlag := addCmd.String("api", "", "Override the backend URL")

	_ = addCmd.Parse(reorderArgs(os.Args[2:]))

	args := addCmd.Args()
	if len(args) < 1 {
		fmt.Println("Usage: linkvault-cli add [options] <url>")
		fmt.Println("\nOptions:")
		addCmd.PrintDefaults()
		os.Exit(1)
	}
	targetURL := args[0]

	if *backendURLFlag != "" {
		config.BackendURL = strings.TrimSuffix(*backendURLFlag, "/")
	}

	if config.Token == "" {
		fmt.Println("Error: LINKVAULT_TOKEN is not set. Please set it in your environment or .env file.")
		os.Exit(1)
	}

	fmt.Printf("Analyzing and saving URL: %s...\n", targetURL)
	
	apiDate := *date
	if apiDate != "" {
		if parsedLocal, err := time.ParseInLocation("2006-01-02", apiDate, time.Local); err == nil {
			apiDate = parsedLocal.Format(time.RFC3339)
		} else if parsedRFC, err := time.Parse(time.RFC3339, apiDate); err == nil {
			apiDate = parsedRFC.Format(time.RFC3339)
		} else {
			fmt.Printf("Error: Invalid date format %q. Expected YYYY-MM-DD or RFC3339.\n", apiDate)
			os.Exit(1)
		}
	}

	analysis, err := addLink(config, targetURL, *notes, apiDate)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nSuccessfully saved link!")
	fmt.Printf("Title:       %s\n", analysis.Title)
	fmt.Printf("Tags:        %s\n", strings.Join(analysis.Tags, ", "))
	if analysis.Description != "" {
		fmt.Printf("Description: %s\n", analysis.Description)
	}
}

func handleList(config *Config) {
	listCmd := flag.NewFlagSet("list", flag.ExitOnError)
	limit := listCmd.Int("limit", 20, "Number of links to show")
	listCmd.IntVar(limit, "l", 20, "Number of links to show (shorthand)")
	format := listCmd.String("format", "table", "Output format: table, csv, json")
	listCmd.StringVar(format, "f", "table", "Output format: table, csv, json (shorthand)")
	backendURLFlag := listCmd.String("api", "", "Override the backend URL")

	_ = listCmd.Parse(reorderArgs(os.Args[2:]))

	if *backendURLFlag != "" {
		config.BackendURL = strings.TrimSuffix(*backendURLFlag, "/")
	}

	if config.Token == "" {
		fmt.Println("Error: LINKVAULT_TOKEN is not set. Please set it in your environment or .env file.")
		os.Exit(1)
	}

	links, err := fetchLinks(config, *limit)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	if len(links) == 0 {
		if *format == "json" {
			fmt.Println("[]")
		} else if *format == "csv" {
			// print header only
			fmt.Println("id,created_at,title,url,tags")
		} else {
			fmt.Println("No links found.")
		}
		return
	}

	switch strings.ToLower(*format) {
	case "json":
		bytes, err := json.MarshalIndent(links, "", "  ")
		if err != nil {
			fmt.Printf("Error encoding JSON: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(bytes))

	case "csv":
		writer := csv.NewWriter(os.Stdout)
		_ = writer.Write([]string{"id", "created_at", "title", "url", "tags"})
		for _, link := range links {
			_ = writer.Write([]string{
				link.ID,
				link.CreatedAt,
				link.Title,
				link.URL,
				strings.Join(link.Tags, ","),
			})
		}
		writer.Flush()

	default: // table
		fmt.Println()
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
		fmt.Fprintln(w, "ID\tADDED\tTITLE\tURL\tTAGS")
		for _, link := range links {
			idVal := link.ID
			if len(idVal) > 20 {
				idVal = idVal[:17] + "..."
			}

			title := link.Title
			if len(title) > 30 {
				title = title[:27] + "..."
			}
			tags := strings.Join(link.Tags, ", ")
			if len(tags) > 20 {
				tags = tags[:17] + "..."
			}

			addedDate := "N/A"
			if parsed, err := time.Parse(time.RFC3339, link.CreatedAt); err == nil {
				addedDate = parsed.Format("2006-01-02")
			}

			fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
				idVal,
				addedDate,
				title,
				link.URL,
				tags,
			)
		}
		w.Flush()
	}
}
func reorderArgs(args []string) []string {
	var flags []string
	var positionals []string

	i := 0
	for i < len(args) {
		if strings.HasPrefix(args[i], "-") {
			flags = append(flags, args[i])
			// If the next arg is not a flag, it's the value for this flag
			if i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
				flags = append(flags, args[i+1])
				i += 2
			} else {
				i++
			}
		} else {
			positionals = append(positionals, args[i])
			i++
		}
	}
	return append(flags, positionals...)
}

// loadConfig loads configuration from env files or system environment
func loadConfig() (*Config, error) {
	envVars := make(map[string]string)
	dir, err := os.Getwd()
	if err == nil {
		for {
			envPath := filepath.Join(dir, ".env")
			if _, err := os.Stat(envPath); err == nil {
				readEnvFile(envPath, envVars)
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}

	token := envVars["LINKVAULT_TOKEN"]
	backendURL := envVars["LINKVAULT_API_URL"]

	// Fallback to system environment variables
	if token == "" {
		token = os.Getenv("LINKVAULT_TOKEN")
	}
	if backendURL == "" {
		backendURL = os.Getenv("LINKVAULT_API_URL")
	}
	if backendURL == "" {
		backendURL = "http://localhost:8080"
	}

	home, err := os.UserHomeDir()
	var configPath string
	if err == nil {
		configPath = filepath.Join(home, ".linkvault-cli.json")
	} else {
		configPath = ".linkvault-cli.json"
	}

	return &Config{
		BackendURL:     strings.TrimSuffix(backendURL, "/"),
		Token:          token,
		ConfigFilePath: configPath,
	}, nil
}

func readEnvFile(path string, vars map[string]string) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	var scanner = struct {
		*bufio.Scanner
	}{bufio.NewScanner(file)}

	for scanner.Scan() {
		line := scanner.Text()
		if strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		parts := strings.SplitN(line, "=", 2)
		if len(parts) == 2 {
			vars[strings.TrimSpace(parts[0])] = strings.Trim(strings.TrimSpace(parts[1]), `"'`)
		}
	}
}

func addLink(config *Config, targetURL, notes, createdAt string) (*AnalyzeResponse, error) {
	url := fmt.Sprintf("%s/api/links", config.BackendURL)
	reqBody, _ := json.Marshal(AnalyzeRequest{
		URL:       targetURL,
		Notes:     notes,
		CreatedAt: createdAt,
	})

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.Token)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("backend error (HTTP %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var analysis AnalyzeResponse
	if err := json.NewDecoder(resp.Body).Decode(&analysis); err != nil {
		return nil, err
	}
	return &analysis, nil
}

func fetchLinks(config *Config, limit int) ([]BackupLink, error) {
	url := fmt.Sprintf("%s/api/backup?limit=%d", config.BackendURL, limit)

	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+config.Token)

	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("backend error (HTTP %d): %s", resp.StatusCode, string(bodyBytes))
	}

	var response BackupResponse
	if err := json.NewDecoder(resp.Body).Decode(&response); err != nil {
		return nil, err
	}
	return response.Links, nil
}

type UpdateLinkRequestPayload struct {
	ID          string    `json:"id"`
	Title       *string   `json:"title,omitempty"`
	Description *string   `json:"description,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	Notes       *string   `json:"notes,omitempty"`
	Star        *string   `json:"star,omitempty"`
	CreatedAt   *string   `json:"created_at,omitempty"`
}

func handleUpdate(config *Config) {
	updateCmd := flag.NewFlagSet("update", flag.ExitOnError)
	title := updateCmd.String("title", "", "Update the title")
	updateCmd.StringVar(title, "t", "", "Update the title (shorthand)")
	description := updateCmd.String("description", "", "Update the description")
	updateCmd.StringVar(description, "desc", "", "Update the description (shorthand)")
	tagsStr := updateCmd.String("tags", "", "Update the tags (comma-separated list)")
	notes := updateCmd.String("notes", "", "Update personal notes")
	updateCmd.StringVar(notes, "n", "", "Update personal notes (shorthand)")
	star := updateCmd.String("star", "", "Update starred status (starred|none)")
	date := updateCmd.String("date", "", "Update creation date (RFC3339 format, or YYYY-MM-DD)")
	updateCmd.StringVar(date, "d", "", "Update creation date (shorthand)")
	backendURLFlag := updateCmd.String("api", "", "Override the backend URL")

	_ = updateCmd.Parse(reorderArgs(os.Args[2:]))

	args := updateCmd.Args()
	if len(args) < 1 {
		fmt.Println("Usage: linkvault-cli update [options] <link-id>")
		fmt.Println("\nOptions:")
		updateCmd.PrintDefaults()
		os.Exit(1)
	}
	linkID := args[0]

	if *backendURLFlag != "" {
		config.BackendURL = strings.TrimSuffix(*backendURLFlag, "/")
	}

	if config.Token == "" {
		fmt.Println("Error: LINKVAULT_TOKEN is not set. Please set it in your environment or .env file.")
		os.Exit(1)
	}

	// We only want to send fields that are explicitly set via command line flags.
	// Since Go's flag package overrides defaults, we check updateCmd.Lookup().Changed.
	// But standard flag doesn't track "Changed" directly unless we use flag.Visit or check parsed parameters.
	// Let's use flag.Visit to know which flags were explicitly set.
	var (
		hasTitle       bool
		hasDescription bool
		hasTags        bool
		hasNotes       bool
		hasStar        bool
		hasDate        bool
	)

	updateCmd.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "title", "t":
			hasTitle = true
		case "description", "desc":
			hasDescription = true
		case "tags":
			hasTags = true
		case "notes", "n":
			hasNotes = true
		case "star":
			hasStar = true
		case "date", "d":
			hasDate = true
		}
	})

	payload := UpdateLinkRequestPayload{ID: linkID}
	if hasTitle {
		payload.Title = title
	}
	if hasDescription {
		payload.Description = description
	}
	if hasTags {
		var tagsList []string
		if *tagsStr != "" {
			parts := strings.Split(*tagsStr, ",")
			for _, part := range parts {
				tagsList = append(tagsList, strings.TrimSpace(part))
			}
		} else {
			tagsList = []string{}
		}
		payload.Tags = &tagsList
	}
	if hasNotes {
		payload.Notes = notes
	}
	if hasStar {
		payload.Star = star
	}
	if hasDate {
		dStr := *date
		// Try parsing as simple YYYY-MM-DD in local time
		if parsedLocal, err := time.ParseInLocation("2006-01-02", dStr, time.Local); err == nil {
			formatted := parsedLocal.Format(time.RFC3339)
			payload.CreatedAt = &formatted
		} else if parsedRFC, err := time.Parse(time.RFC3339, dStr); err == nil {
			formatted := parsedRFC.Format(time.RFC3339)
			payload.CreatedAt = &formatted
		} else {
			fmt.Printf("Error: Invalid date format %q. Expected YYYY-MM-DD or RFC3339.\n", dStr)
			os.Exit(1)
		}
	}

	// Check if we have any changes to update
	if !hasTitle && !hasDescription && !hasTags && !hasNotes && !hasStar && !hasDate {
		fmt.Println("Error: At least one field to update must be specified.")
		os.Exit(1)
	}

	url := fmt.Sprintf("%s/api/links/update", config.BackendURL)
	reqBody, err := json.Marshal(payload)
	if err != nil {
		fmt.Printf("Error encoding request: %v\n", err)
		os.Exit(1)
	}

	req, err := http.NewRequest("POST", url, bytes.NewBuffer(reqBody))
	if err != nil {
		fmt.Printf("Error creating request: %v\n", err)
		os.Exit(1)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+config.Token)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		fmt.Printf("Network error: %v\n", err)
		os.Exit(1)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		bodyBytes, _ := io.ReadAll(resp.Body)
		fmt.Printf("Error updating link (HTTP %d): %s\n", resp.StatusCode, string(bodyBytes))
		os.Exit(1)
	}

	fmt.Println("Successfully updated link fields!")
}
