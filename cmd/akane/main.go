// Command akane is the local operator CLI for pairing and inspecting sessions.
// QR output is intentional here and only here: it stays on the operator's terminal.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/mdp/qrterminal/v3"

	"github.com/akane-bot/akane/internal/infrastructure/config"
	"github.com/akane-bot/akane/internal/infrastructure/logging"
	"github.com/akane-bot/akane/internal/whatsapp"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "akane:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		usage()
		return errors.New("missing command")
	}
	switch args[0] {
	case "pair":
		return pair(args[1:])
	case "devices":
		return devices(args[1:])
	default:
		usage()
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: akane <pair|devices> [-config path] [-jid jid] [-phone number]")
}

// openStore loads config and opens the whatsmeow store; caller closes the store.
func openStore(configPath string) (*whatsapp.Store, *slog.Logger, error) {
	if configPath == "" {
		if _, err := os.Stat("config.yaml"); err == nil {
			configPath = "config.yaml"
		}
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, nil, err
	}
	log, err := logging.New(cfg.Logging.Level, cfg.Logging.Format)
	if err != nil {
		return nil, nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(cfg.Database.ConnectTimeout)*time.Second)
	defer cancel()

	store, err := whatsapp.OpenStore(ctx, cfg.Database.URL, cfg.WhatsApp.StoreSchema, log)
	if err != nil {
		return nil, nil, err
	}
	return store, log, nil
}

func devices(args []string) error {
	fs := flag.NewFlagSet("devices", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to config.yaml")
	if err := fs.Parse(args); err != nil {
		return err
	}

	store, _, err := openStore(*configPath)
	if err != nil {
		return err
	}
	defer store.Close()

	jids, err := store.ListDevices(context.Background())
	if err != nil {
		return err
	}
	for _, jid := range jids {
		fmt.Println(jid)
	}
	if len(jids) == 0 {
		fmt.Fprintln(os.Stderr, "no paired devices")
	}
	return nil
}

func pair(args []string) error {
	fs := flag.NewFlagSet("pair", flag.ContinueOnError)
	configPath := fs.String("config", "", "path to config.yaml")
	jidFlag := fs.String("jid", "", "device JID to pair/reconnect (default: sole device or new)")
	phoneFlag := fs.String("phone", "", "pair with an 8-digit code for this phone number instead of a QR (digits with country code)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	store, _, err := openStore(*configPath)
	if err != nil {
		return err
	}
	defer store.Close()

	jid := *jidFlag
	if jid == "" {
		jids, err := store.ListDevices(context.Background())
		if err != nil {
			return err
		}
		switch len(jids) {
		case 0:
		case 1:
			jid = jids[0]
		default:
			return fmt.Errorf("multiple devices paired; pass -jid from: %v", jids)
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	client, err := store.NewClient(ctx, jid)
	if err != nil {
		return err
	}
	defer client.Close()

	if client.JID() != "" {
		fmt.Printf("already paired: %s\n", client.JID())
		return nil
	}

	pairing := client.Pairing()

	connectErr := make(chan error, 1)
	go func() { connectErr <- client.Connect(ctx) }()

	requestedCode := false
	printPrompt := func() {
		if *phoneFlag != "" {
			fmt.Println("Waiting for the pairing socket…")
		} else {
			fmt.Println("Scan with WhatsApp → Linked devices → Link a device")
		}
	}
	printPrompt()

	for {
		select {
		case update, ok := <-pairing:
			if !ok {
				return errors.New("pairing ended unexpectedly")
			}
			if update.Code != "" && *phoneFlag != "" && !requestedCode {
				// The first QR event means the socket is established; only
				// then is the pairing-code request valid.
				requestedCode = true
				code, err := client.PairPhone(ctx, *phoneFlag)
				if err != nil {
					return err
				}
				fmt.Printf("Pairing code: %s\nEnter it in WhatsApp → Linked devices → Link with phone number.\n", code)
			}
			if update.Code != "" && *phoneFlag == "" {
				// With a pairing code the QR stream still arrives; ignore it.
				qrterminal.GenerateWithConfig(update.Code, qrterminal.Config{
					Level:      qrterminal.L,
					Writer:     os.Stdout,
					HalfBlocks: true,
				})
			}
			if update.Err != nil {
				return update.Err
			}
			if update.Done {
				fmt.Printf("paired: %s\n", client.JID())
				return nil
			}
		case err := <-connectErr:
			if err != nil {
				return err
			}
			if client.JID() != "" {
				fmt.Printf("paired: %s\n", client.JID())
				return nil
			}
			// The socket is up but pairing is not finished: QR/code pairing
			// continues on the pairing channel, so keep waiting.
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
