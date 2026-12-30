package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
	"github.com/jiva-studio/numen/libs/shared/identity"
)

func runListDevices(ctx context.Context, args []string, out io.Writer) error {
	flags := flag.NewFlagSet("list-devices", flag.ContinueOnError)
	server := flags.String("sign-in-server", "", "address of the account server, as Numen Sync has it in its setting signInServer")
	words := flags.String("words", "", "the recovery words of the account, separated by spaces")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *server == "" || *words == "" {
		return errors.New("list-devices needs -sign-in-server and -words")
	}
	parsed, err := identity.ParseRecoveryWords(strings.Fields(*words))
	if err != nil {
		return err
	}
	root, err := parsed.DeriveRecoveryKey()
	if err != nil {
		return err
	}
	fingerprints, err := readDevices(ctx, *server, root)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(fingerprints)
}

func readDevices(ctx context.Context, server string, root identity.RecoveryKey) ([]string, error) {
	client := &http.Client{Timeout: requestTimeout}
	rootSignKey := root.Public().Sign
	challenge, err := accountclient.NewSignInClient(server, client, newClock().Now).GetChainReadChallenge(ctx, rootSignKey)
	if err != nil {
		return nil, err
	}
	signature := root.SignForRecovery(accountprotocol.AccountPluginID, challenge.Message)
	account, err := accountclient.NewAccountClient(server, client, func() string { return "" }).GetAccountChainByRoot(ctx, challenge.ID, rootSignKey, signature[:])
	if err != nil {
		return nil, err
	}
	fingerprints := []string{}
	if !account.IsFound {
		return fingerprints, nil
	}
	chain, err := identity.ParseChain(account.Chain)
	if err != nil {
		return nil, fmt.Errorf("read the chain the server holds: %w", err)
	}
	for _, device := range chain.GetRoster().ListActive() {
		fingerprints = append(fingerprints, device.Public.Fingerprint().String())
	}
	return fingerprints, nil
}
