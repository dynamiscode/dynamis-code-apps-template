package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"

	"example.com/dynamis-code/apps-template/internal/scaffold"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	flags := flag.NewFlagSet("scaffold", flag.ContinueOnError)
	flags.SetOutput(os.Stderr)
	input := scaffold.Input{}
	flags.StringVar(&input.Destination, "output", "", "new application directory")
	flags.StringVar(&input.Name, "name", "", "application display name")
	flags.StringVar(&input.Module, "module", "", "Go module path")
	flags.StringVar(&input.RepositoryURL, "repository", "", "application repository URL")
	flags.StringVar(&input.SecurityURL, "security-url", "", "private security-reporting URL")
	flags.StringVar(&input.Maintainer, "maintainer", "", "repository maintainer")
	flags.StringVar(&input.SourceURL, "source", "", "released-template source URL")
	flags.StringVar(&input.Version, "version", "", "released-template semantic version")
	flags.StringVar(&input.Commit, "commit", "", "released-template full commit SHA")
	capabilities := flags.String("capabilities", "", "selected capabilities, comma-separated")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() != 0 {
		return errors.New("unexpected positional arguments")
	}
	for _, value := range strings.Split(*capabilities, ",") {
		if value != "" {
			input.Capabilities = append(input.Capabilities, scaffold.CapabilityID(value))
		}
	}
	return scaffold.Generate(context.Background(), input)
}
