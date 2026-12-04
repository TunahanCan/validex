package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type runningServerState struct {
	PID       int    `json:"pid"`
	URL       string `json:"url"`
	Host      string `json:"host"`
	Port      int    `json:"port"`
	DataDir   string `json:"dataDir"`
	Portable  bool   `json:"portable"`
	Token     string `json:"token"`
	StartedAt string `json:"startedAt"`
}

func readRunningServerState(path string) (runningServerState, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return runningServerState{}, err
	}
	var state runningServerState
	if err := json.Unmarshal(raw, &state); err != nil {
		return runningServerState{}, err
	}
	return state, nil
}

func probeServerHealth(url string) bool {
	if strings.TrimSpace(url) == "" {
		return false
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get(strings.TrimRight(url, "/") + "/__validex__/health")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func requestGracefulShutdown(state runningServerState) bool {
	if strings.TrimSpace(state.URL) == "" || strings.TrimSpace(state.Token) == "" {
		return false
	}
	req, err := http.NewRequest(http.MethodPost, strings.TrimRight(state.URL, "/")+"/__validex__/shutdown", nil)
	if err != nil {
		return false
	}
	req.Header.Set("X-Validex-Control-Token", state.Token)
	client := &http.Client{Timeout: 1500 * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

func stopServerByStateFile(statePath string, quiet bool) {
	state, err := readRunningServerState(statePath)
	if err != nil {
		if !quiet {
			fmt.Println("Calisan bir Validex server bulunamadi.")
		}
		return
	}

	stoppedViaHTTP := requestGracefulShutdown(state)
	if !stoppedViaHTTP {
		terminateProcessFallback(state.PID)
	}

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if !isProcessAlive(state.PID) && !probeServerHealth(state.URL) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = os.Remove(statePath)

	if !quiet {
		fmt.Printf("Validex server durduruldu (PID: %d).\n", state.PID)
	}
}

func runServerStart(args []string) {
	fs := flag.NewFlagSet("server-start", flag.ExitOnError)
	binary := fs.String("binary", filepath.Join("build", "bin", "validex-server"), "server binary path")
	host := fs.String("host", "127.0.0.1", "bind host (loopback default prevents firewall prompts)")
	port := fs.Int("port", 0, "bind port (0 picks an automatic free port)")
	statePath := fs.String("state", filepath.Join("build", "bin", "validex-server.json"), "server state file")
	logPath := fs.String("log", filepath.Join("build", "bin", "validex-server.log"), "server log file")
	portable := fs.Bool("portable", false, "force portable mode")
	_ = fs.Parse(args)

	absBin, err := filepath.Abs(*binary)
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build server-start: %v\n", err)
		os.Exit(1)
	}
	if _, err := os.Stat(absBin); err != nil {
		fmt.Fprintf(os.Stderr, "validex-build server-start: binary not found at %s\n", absBin)
		os.Exit(1)
	}

	// Cleanly stop any previously running server first.
	stopServerByStateFile(*statePath, true)
	_ = os.Remove(*statePath)
	_ = os.MkdirAll(filepath.Dir(*logPath), 0o755)

	logFile, err := os.OpenFile(*logPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		fmt.Fprintf(os.Stderr, "validex-build server-start: open log file: %v\n", err)
		os.Exit(1)
	}

	cmdArgs := []string{
		"--server",
		"--no-open",
		"--host", *host,
		"--port", fmt.Sprintf("%d", *port),
		"--state-file", *statePath,
	}
	if *portable {
		cmdArgs = append(cmdArgs, "--portable")
	}

	cmd := exec.Command(absBin, cmdArgs...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	configureDetachedProcess(cmd)

	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		fmt.Fprintf(os.Stderr, "validex-build server-start: %v\n", err)
		os.Exit(1)
	}
	pid := cmd.Process.Pid
	_ = cmd.Process.Release()
	_ = logFile.Close()

	var state runningServerState
	deadline := time.Now().Add(6 * time.Second)
	for time.Now().Before(deadline) {
		if s, err := readRunningServerState(*statePath); err == nil && s.URL != "" {
			state = s
			break
		}
		if !isProcessAlive(pid) {
			rawLog, _ := os.ReadFile(*logPath)
			fmt.Fprintf(os.Stderr, "Validex server baslatilamadi:\n%s\n", strings.TrimSpace(string(rawLog)))
			os.Exit(1)
		}
		time.Sleep(100 * time.Millisecond)
	}

	if state.URL == "" {
		fmt.Fprintf(os.Stderr, "Validex server baslatildi (PID: %d) fakat durum dosyasi okunamadi. Log: %s\n", pid, *logPath)
		os.Exit(1)
	}

	fmt.Println("Validex yerel sunucu arka planda baslatildi!")
	fmt.Printf("  Tarayici URL : %s\n", state.URL)
	fmt.Printf("  PID          : %d\n", state.PID)
	fmt.Printf("  Veri Dizini  : %s\n", state.DataDir)
	fmt.Printf("  Log          : %s\n", *logPath)
	fmt.Println("  Durdurmak    : make server-stop")
}

func runServerStatus(args []string) {
	fs := flag.NewFlagSet("server-status", flag.ExitOnError)
	statePath := fs.String("state", filepath.Join("build", "bin", "validex-server.json"), "server state file")
	_ = fs.Parse(args)

	state, err := readRunningServerState(*statePath)
	if err != nil {
		fmt.Println("Validex server calismiyor.")
		return
	}

	alive := probeServerHealth(state.URL) || isProcessAlive(state.PID)
	if !alive {
		_ = os.Remove(*statePath)
		fmt.Println("Validex server calismiyor (eski durum dosyasi temizlendi).")
		return
	}
	fmt.Printf("Validex server calisiyor (PID: %d) -> %s\n", state.PID, state.URL)
}

func runServerStop(args []string) {
	fs := flag.NewFlagSet("server-stop", flag.ExitOnError)
	statePath := fs.String("state", filepath.Join("build", "bin", "validex-server.json"), "server state file")
	_ = fs.Parse(args)

	stopServerByStateFile(*statePath, false)
}
