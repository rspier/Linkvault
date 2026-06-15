package main

import (
	"bufio"
	"bytes"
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
	fmt.Println("      -api <url>         Override backend API URL")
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
	analysis, err := addLink(config, targetURL, *notes, *date)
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
	backendURLFlag := listCmd.String("api", "", "Override the backend URL")

	_ = listCmd.Parse(reorderArgs(os.Args[2:]))

	if *backendURLFlag != "" {
		config.BackendURL = strings.TrimSuffix(*backendURLFlag, "/")
	}

	if config.Token == "" {
		fmt.Println("Error: LINKVAULT_TOKEN is not set. Please set it in your environment or .env file.")
		os.Exit(1)
	}

	fmt.Println("Fetching links...")
	links, err := fetchLinks(config, *limit)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		os.Exit(1)
	}

	if len(links) == 0 {
		fmt.Println("No links found.")
		return
	}

	fmt.Println()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 3, ' ', 0)
	fmt.Fprintln(w, "ADDED\tTITLE\tURL\tTAGS")
	for _, link := range links {
		title := link.Title
		if len(title) > 40 {
			title = title[:37] + "..."
		}
		tags := strings.Join(link.Tags, ", ")
		if len(tags) > 25 {
			tags = tags[:22] + "..."
		}

		addedDate := "N/A"
		if parsed, err := time.Parse(time.RFC3339, link.CreatedAt); err == nil {
			addedDate = parsed.Format("2006-01-02")
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n",
			addedDate,
			title,
			link.URL,
			tags,
		)
	}
	w.Flush()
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
