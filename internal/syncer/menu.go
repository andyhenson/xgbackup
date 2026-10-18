package syncer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Menu configures the sync client and can back up now or on a daily schedule.
func Menu() error {
	dir, err := ProfileDir()
	if err != nil {
		return err
	}
	in := bufio.NewReader(os.Stdin)
	for {
		prof, err := LoadProfile(dir)
		if err != nil {
			return err
		}
		fmt.Println()
		fmt.Println("XG Backup")
		if prof.Host != "" {
			port := prof.Port
			if port == 0 {
				port = 22
			}
			fmt.Printf("Vault: %s:%d  user %s\n", prof.Host, port, prof.User)
		}
		if len(prof.Srcs) > 0 {
			fmt.Printf("Sources: %s\n", strings.Join(prof.Srcs, ", "))
		}
		if prof.Schedule != "" {
			fmt.Printf("Daily backup: %s\n", prof.Schedule)
		}
		fmt.Println("1. Vault connection")
		fmt.Println("2. Source folders")
		fmt.Println("3. Back up now")
		fmt.Println("4. Schedule")
		fmt.Println("5. Leave")
		choice, err := ask(in, "Choose")
		if err != nil {
			return err
		}
		switch strings.TrimSpace(choice) {
		case "1":
			err = menuConnection(in, dir)
		case "2":
			err = menuSources(in, dir)
		case "3":
			err = menuRun(dir)
		case "4":
			err = menuSchedule(in, dir)
		case "5":
			return nil
		default:
			fmt.Println("Choose 1, 2, 3, 4, or 5.")
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s\n", err)
		}
	}
}

func menuConnection(in *bufio.Reader, dir string) error {
	prof, err := LoadProfile(dir)
	if err != nil {
		return err
	}
	host, err := askDefault(in, "Vault address", prof.Host)
	if err != nil {
		return err
	}
	portText := ""
	if prof.Port != 0 {
		portText = strconv.Itoa(prof.Port)
	}
	portRaw, err := askDefault(in, "Port", portText)
	if err != nil {
		return err
	}
	port := 22
	if strings.TrimSpace(portRaw) != "" {
		port, err = strconv.Atoi(strings.TrimSpace(portRaw))
		if err != nil || port < 1 || port > 65535 {
			return fmt.Errorf("port must be a number from 1 to 65535")
		}
	}
	user, err := askDefault(in, "Client user", prof.User)
	if err != nil {
		return err
	}
	key, err := askDefault(in, "Private key file", prof.Key)
	if err != nil {
		return err
	}
	if host == "" || user == "" || key == "" {
		return fmt.Errorf("address, user, and key file are required")
	}
	prof.Host = host
	prof.Port = port
	prof.User = user
	prof.Key = key
	if err := SaveProfile(dir, prof); err != nil {
		return err
	}
	return EnsureHostKey(host, port, KnownHostsPath(dir), func(fingerprint string) (bool, error) {
		fmt.Printf("Host key fingerprint: %s\n", fingerprint)
		answer, err := ask(in, "Accept this host key? [y/n]")
		if err != nil {
			return false, err
		}
		answer = strings.ToLower(strings.TrimSpace(answer))
		return answer == "y" || answer == "yes", nil
	})
}

func menuSources(in *bufio.Reader, dir string) error {
	for {
		prof, err := LoadProfile(dir)
		if err != nil {
			return err
		}
		fmt.Println()
		if len(prof.Srcs) == 0 {
			fmt.Println("No source folders yet.")
		} else {
			for i, src := range prof.Srcs {
				fmt.Printf("%d. %s\n", i+1, src)
			}
		}
		fmt.Println("a. Add a folder")
		fmt.Println("r. Remove a folder")
		fmt.Println("b. Back")
		choice, err := ask(in, "Choose")
		if err != nil {
			return err
		}
		switch strings.ToLower(strings.TrimSpace(choice)) {
		case "b":
			return nil
		case "a":
			path, err := ask(in, "Folder to back up")
			if err != nil {
				return err
			}
			path = strings.TrimSpace(path)
			if path == "" {
				continue
			}
			info, err := os.Stat(path)
			if err != nil {
				return err
			}
			if !info.IsDir() {
				return fmt.Errorf("%s is not a folder", path)
			}
			prof.Srcs = append(prof.Srcs, filepath.Clean(path))
			if err := SaveProfile(dir, prof); err != nil {
				return err
			}
		case "r":
			raw, err := ask(in, "Number to remove")
			if err != nil {
				return err
			}
			n, err := strconv.Atoi(strings.TrimSpace(raw))
			if err != nil || n < 1 || n > len(prof.Srcs) {
				fmt.Println("That number is not in the list.")
				continue
			}
			prof.Srcs = append(prof.Srcs[:n-1], prof.Srcs[n:]...)
			if err := SaveProfile(dir, prof); err != nil {
				return err
			}
		default:
			fmt.Println("Choose a, r, or b.")
		}
	}
}

func menuRun(dir string) error {
	res, err := RunSaved(dir)
	if err != nil {
		return err
	}
	fmt.Printf("uploaded=%d identical=%d deleted=%d\n", res.Uploaded, res.Identical, res.Deleted)
	return nil
}

func menuSchedule(in *bufio.Reader, dir string) error {
	prof, err := LoadProfile(dir)
	if err != nil {
		return err
	}
	if prof.Schedule == "" {
		fmt.Println("No daily backup is set.")
	} else {
		fmt.Printf("Daily backup: %s\n", prof.Schedule)
	}
	fmt.Println("1. Set a daily time")
	fmt.Println("2. Clear the schedule")
	fmt.Println("3. Back")
	choice, err := ask(in, "Choose")
	if err != nil {
		return err
	}
	switch strings.TrimSpace(choice) {
	case "1":
		raw, err := ask(in, "Time (HH:MM)")
		if err != nil {
			return err
		}
		return ApplySchedule(dir, strings.TrimSpace(raw))
	case "2":
		return ApplySchedule(dir, "")
	default:
		return nil
	}
}

func ask(in *bufio.Reader, label string) (string, error) {
	fmt.Printf("%s: ", label)
	line, err := in.ReadString('\n')
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(line), nil
}

func askDefault(in *bufio.Reader, label, current string) (string, error) {
	if current != "" {
		fmt.Printf("%s [%s]: ", label, current)
	} else {
		fmt.Printf("%s: ", label)
	}
	line, err := in.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSpace(line)
	if line == "" {
		return current, nil
	}
	return line, nil
}
