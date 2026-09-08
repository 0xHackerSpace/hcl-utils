// Package cli exposes the hcl-utils command-line interface.
package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/0xHackerSpace/hcl-utils/internal/addons"
	"github.com/0xHackerSpace/hcl-utils/internal/canonical"
	"github.com/0xHackerSpace/hcl-utils/internal/contracts"
	"github.com/0xHackerSpace/hcl-utils/internal/core"
	"github.com/0xHackerSpace/hcl-utils/internal/ows"
	"github.com/0xHackerSpace/hcl-utils/internal/schemas"
	"github.com/spf13/cobra"
)

const (
	exitSuccess = 0
	exitFailure = 1
	exitUsage   = 2
)

// resolveRemoteUsage documents the one flag that lets a run reach the network.
const resolveRemoteUsage = "allow http(s) profile references to be fetched"

// environment carries everything a command writes to, so the CLI stays
// testable without touching the process streams.
type environment struct {
	stdout io.Writer
	stderr io.Writer
}

// Main runs the CLI against the process streams and returns its exit code.
func Main(arguments []string) int {
	return Run(arguments, os.Stdout, os.Stderr)
}

// Run executes one command line and returns its exit code.
func Run(arguments []string, stdout io.Writer, stderr io.Writer) int {
	env := &environment{stdout: stdout, stderr: stderr}
	status := exitSuccess
	root := buildRoot(env, &status)
	root.SetArgs(arguments)
	root.SetOut(stdout)
	root.SetErr(stderr)
	if err := root.Execute(); err != nil {
		fmt.Fprintf(stderr, "hcl-utils: %s\n", err)
		return exitUsage
	}
	return status
}

func buildRoot(env *environment, status *int) *cobra.Command {
	root := &cobra.Command{
		Use:           "hcl-utils",
		Short:         "Validate and synthesize HCL, JSON, and YAML documents",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetHelpTemplate(root.HelpTemplate())
	root.AddCommand(
		buildValidate(env, status),
		buildSynth(env, status),
		buildContract(env, status),
		buildAddons(env, status),
	)
	return root
}

func buildValidate(env *environment, status *int) *cobra.Command {
	var input string
	var resolveRemote bool
	inputFormat := newChoice("hcl", core.InputFormats()...)
	diagnosticFormat := newChoice("text", "text", "json")
	profile := newOptionalChoice(ows.Profiles()...)

	command := &cobra.Command{
		Use:   "validate",
		Short: "Validate every input document without writing output",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.runValidate(validationRequest{
				inputPath:        input,
				inputFormat:      inputFormat.value,
				diagnosticFormat: diagnosticFormat.value,
				profile:          profile.value,
				resolveRemote:    resolveRemote,
			})
			return nil
		},
	}
	command.Flags().StringVar(&input, "input", "", "input file or directory")
	command.Flags().Var(inputFormat, "input-format", inputFormat.usage("input format"))
	command.Flags().Var(diagnosticFormat, "diagnostic-format", diagnosticFormat.usage("diagnostic format"))
	command.Flags().Var(profile, "profile", profile.usage("specification profile"))
	command.Flags().BoolVar(&resolveRemote, "resolve-remote", false, resolveRemoteUsage)
	_ = command.MarkFlagRequired("input")
	return command
}

func buildSynth(env *environment, status *int) *cobra.Command {
	var input string
	var output string
	var overwrite bool
	var resolveRemote bool
	inputFormat := newChoice("hcl", core.InputFormats()...)
	outputFormat := newChoice("hcl", core.OutputFormats()...)
	diagnosticFormat := newChoice("text", "text", "json")
	profile := newOptionalChoice(ows.Profiles()...)

	command := &cobra.Command{
		Use:   "synth",
		Short: "Synthesize every input document into the requested output format",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.synthesize(synthesisRequest{
				inputPath:        input,
				inputFormat:      inputFormat.value,
				outputPath:       output,
				outputFormat:     outputFormat.value,
				overwrite:        overwrite,
				diagnosticFormat: diagnosticFormat.value,
				profile:          profile.value,
				resolveRemote:    resolveRemote,
			})
			return nil
		},
	}
	command.Flags().StringVar(&input, "input", "", "input file or directory")
	command.Flags().Var(inputFormat, "input-format", inputFormat.usage("input format"))
	command.Flags().Var(diagnosticFormat, "diagnostic-format", diagnosticFormat.usage("diagnostic format"))
	command.Flags().StringVar(&output, "output", "", "output file or directory")
	command.Flags().Var(outputFormat, "output-format", outputFormat.usage("output format"))
	command.Flags().Var(profile, "profile", profile.usage("specification profile"))
	command.Flags().BoolVar(&resolveRemote, "resolve-remote", false, resolveRemoteUsage)
	command.Flags().BoolVar(&overwrite, "overwrite", false, "replace the outputs of this run")
	_ = command.MarkFlagRequired("input")
	_ = command.MarkFlagRequired("output")
	return command
}

func buildContract(env *environment, status *int) *cobra.Command {
	command := &cobra.Command{
		Use:   "contract",
		Short: "Create, list, and run reusable synthesis contracts",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	command.AddCommand(
		buildContractCreate(env, status),
		buildContractList(env, status),
		buildContractRun(env, status),
	)
	return command
}

func buildContractCreate(env *environment, status *int) *cobra.Command {
	var input string
	var output string
	var schema string
	var addonNames []string
	var overwrite bool
	inputFormat := newChoice("hcl", core.InputFormats()...)
	outputFormat := newChoice("hcl", core.OutputFormats()...)
	addonsMode := newChoice("batch", "batch", "each")
	profile := newOptionalChoice(ows.Profiles()...)

	command := &cobra.Command{
		Use:   "create <name>",
		Short: "Save one synthesis recipe in the project",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.createContract(contracts.Contract{
				Name:         args[0],
				Input:        filepath.FromSlash(input),
				Output:       filepath.FromSlash(output),
				InputFormat:  inputFormat.value,
				OutputFormat: outputFormat.value,
				Addons:       addonNames,
				AddonsMode:   addonsMode.value,
				Schema:       filepath.FromSlash(schema),
				Profile:      profile.value,
			}, overwrite)
			return nil
		},
	}
	command.Flags().StringVar(&input, "input", "", "project-relative input path")
	command.Flags().StringVar(&output, "output", "", "project-relative output path")
	command.Flags().Var(inputFormat, "input-format", inputFormat.usage("input format"))
	command.Flags().Var(outputFormat, "output-format", outputFormat.usage("output format"))
	command.Flags().StringArrayVar(&addonNames, "addons", nil, "addon to run, repeatable and ordered")
	command.Flags().Var(addonsMode, "addons-mode", addonsMode.usage("addon execution scope"))
	command.Flags().StringVar(&schema, "schema", "", "project-relative JSON Schema path")
	command.Flags().Var(profile, "profile", profile.usage("specification profile"))
	command.Flags().BoolVar(&overwrite, "overwrite", false, "replace an existing contract")
	_ = command.MarkFlagRequired("input")
	_ = command.MarkFlagRequired("output")
	return command
}

func buildContractList(env *environment, status *int) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List every contract saved in the project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.listContracts()
			return nil
		},
	}
}

func buildContractRun(env *environment, status *int) *cobra.Command {
	var overwrite bool
	var resolveRemote bool
	diagnosticFormat := newChoice("text", "text", "json")

	command := &cobra.Command{
		Use:   "run <name>",
		Short: "Run one saved contract",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.runContract(args[0], overwrite, diagnosticFormat.value, resolveRemote)
			return nil
		},
	}
	command.Flags().BoolVar(&overwrite, "overwrite", false, "replace the outputs of this run")
	command.Flags().Var(diagnosticFormat, "diagnostic-format", diagnosticFormat.usage("diagnostic format"))
	command.Flags().BoolVar(&resolveRemote, "resolve-remote", false, resolveRemoteUsage)
	return command
}

func buildAddons(env *environment, status *int) *cobra.Command {
	command := &cobra.Command{
		Use:   "addons",
		Short: "Create and list project addons",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}

	var overwrite bool
	create := &cobra.Command{
		Use:   "create <name>",
		Short: "Create one addon skeleton",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.createAddon(args[0], overwrite)
			return nil
		},
	}
	create.Flags().BoolVar(&overwrite, "overwrite", false, "replace an existing addon")

	list := &cobra.Command{
		Use:   "list",
		Short: "List every addon in the project",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			*status = env.listAddons()
			return nil
		},
	}
	command.AddCommand(create, list)
	return command
}

// validationRequest is one validate run.
type validationRequest struct {
	inputPath        string
	inputFormat      string
	diagnosticFormat string
	profile          string
	resolveRemote    bool
}

// runValidate parses every discovered document and reports all diagnostics.
func (env *environment) runValidate(request validationRequest) int {
	sources, documents, diagnostics, err := env.readDocuments(request.inputPath, request.inputFormat)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: request.inputPath, Message: err.Error()}}, request.diagnosticFormat,
		)
		return exitFailure
	}
	if len(diagnostics) > 0 {
		env.writeDiagnostics(diagnostics, request.diagnosticFormat)
		return exitFailure
	}
	if request.profile == "" {
		return exitSuccess
	}

	_, diagnostics, blocked := applyProfile(profileRequest{
		root:          profileRoot("", request.inputPath),
		resolveRemote: request.resolveRemote,
	}, sources, documents)
	if len(diagnostics) > 0 {
		env.writeDiagnostics(diagnostics, request.diagnosticFormat)
	}
	if blocked {
		return exitFailure
	}
	return exitSuccess
}

// profileRequest carries what a profile needs beyond the documents themselves.
type profileRequest struct {
	root          string
	resolveRemote bool
}

// applyProfile runs the profile over every document, returning the mapped
// documents, one diagnostic per problem, and whether any of them fails the run.
// Warnings are reported and do not.
func applyProfile(
	request profileRequest,
	sources []core.SourceFile,
	documents []*canonical.Object,
) ([]*canonical.Object, []core.Diagnostic, bool) {
	mapped := make([]*canonical.Object, 0, len(documents))
	diagnostics := []core.Diagnostic{}
	blocked := false
	resolution := ows.Resolution{Root: request.root, AllowRemote: request.resolveRemote}
	for index, document := range documents {
		workflow, problems := ows.Apply(document, resolution)
		mapped = append(mapped, workflow)
		for _, problem := range problems {
			diagnostics = append(diagnostics, core.Diagnostic{
				Path:    sources[index].Path,
				Message: problem.Format(),
			})
		}
		blocked = blocked || ows.Blocks(problems)
	}
	return mapped, diagnostics, blocked
}

// profileRoot bounds every file:// reference a profile resolves. Inside a
// contract project that is the project; otherwise it is the input tree.
func profileRoot(projectRoot string, inputPath string) string {
	if projectRoot != "" {
		return projectRoot
	}
	if isDirectory(inputPath) {
		return core.ResolvePath(inputPath)
	}
	return core.ResolvePath(filepath.Dir(inputPath))
}

func (env *environment) readDocuments(
	inputPath string,
	inputFormat string,
) ([]core.SourceFile, []*canonical.Object, []core.Diagnostic, error) {
	sources, err := core.DiscoverSources(inputPath, inputFormat)
	if err != nil {
		return nil, nil, nil, err
	}
	documents := make([]*canonical.Object, 0, len(sources))
	diagnostics := []core.Diagnostic{}
	for _, source := range sources {
		document, err := core.ParseDocument(source.Path, inputFormat)
		if err != nil {
			diagnostics = append(diagnostics, core.Diagnostic{Path: source.Path, Message: err.Error()})
			continue
		}
		documents = append(documents, document)
	}
	return sources, documents, diagnostics, nil
}

// synthesisRequest is one full input-to-output run, with or without a contract.
type synthesisRequest struct {
	inputPath        string
	inputFormat      string
	outputPath       string
	outputFormat     string
	overwrite        bool
	diagnosticFormat string
	projectRoot      string
	contractName     string
	addonNames       []string
	addonsMode       string
	schemaPath       string
	profile          string
	resolveRemote    bool
}

// synthesize runs the whole pipeline: input, schema, addons, then output.
func (env *environment) synthesize(request synthesisRequest) int {
	sources, documents, diagnostics, err := env.readDocuments(request.inputPath, request.inputFormat)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: errorPath(err, request.inputPath), Message: err.Error()}},
			request.diagnosticFormat,
		)
		return exitFailure
	}
	if len(diagnostics) > 0 {
		env.writeDiagnostics(diagnostics, request.diagnosticFormat)
		return exitFailure
	}

	if request.profile != "" {
		mapped, profileDiagnostics, blocked := applyProfile(profileRequest{
			root:          profileRoot(request.projectRoot, request.inputPath),
			resolveRemote: request.resolveRemote,
		}, sources, documents)
		if len(profileDiagnostics) > 0 {
			env.writeDiagnostics(profileDiagnostics, request.diagnosticFormat)
		}
		if blocked {
			return exitFailure
		}
		documents = mapped
	}

	if request.schemaPath != "" {
		validator, err := schemas.Load(request.schemaPath)
		if err != nil {
			env.writeDiagnostics(
				[]core.Diagnostic{{Path: errorPath(err, request.inputPath), Message: err.Error()}},
				request.diagnosticFormat,
			)
			return exitFailure
		}
		pairs := make([]schemas.Document, 0, len(sources))
		for index, source := range sources {
			pairs = append(pairs, schemas.Document{Source: source.Path, Document: documents[index]})
		}
		if violations := validator.ValidateDocuments(pairs); len(violations) > 0 {
			reported := make([]core.Diagnostic, 0, len(violations))
			for _, violation := range violations {
				reported = append(reported, core.Diagnostic{
					Path:    violation.Source,
					Message: violation.Format(),
				})
			}
			env.writeDiagnostics(reported, request.diagnosticFormat)
			return exitFailure
		}
	}

	if len(request.addonNames) > 0 {
		if request.projectRoot == "" || request.contractName == "" {
			env.writeDiagnostics(
				[]core.Diagnostic{{
					Path:    request.inputPath,
					Message: "addons require a project root and contract name",
				}},
				request.diagnosticFormat,
			)
			return exitFailure
		}
		carriers := make([]*addons.Document, 0, len(sources))
		for index, source := range sources {
			carriers = append(carriers, &addons.Document{
				Data:         documents[index],
				Source:       source.Path,
				RelativePath: filepath.ToSlash(source.RelativePath),
			})
		}
		context := addons.Context{
			ProjectRoot:  request.projectRoot,
			ContractName: request.contractName,
			InputFormat:  request.inputFormat,
			OutputFormat: request.outputFormat,
			AddonsMode:   request.addonsMode,
		}
		if err := addons.Apply(request.projectRoot, context, request.addonNames, carriers); err != nil {
			env.writeDiagnostics(
				[]core.Diagnostic{{Path: errorPath(err, request.inputPath), Message: err.Error()}},
				request.diagnosticFormat,
			)
			return exitFailure
		}
		for index, carrier := range carriers {
			documents[index] = carrier.Data
		}
	}

	inputIsDirectory := isDirectory(request.inputPath)
	plans, err := core.BuildOutputPlans(
		sources, documents, request.outputPath, inputIsDirectory, request.outputFormat,
	)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: errorPath(err, request.inputPath), Message: err.Error()}},
			request.diagnosticFormat,
		)
		return exitFailure
	}
	if err := core.Publish(plans, request.overwrite); err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: errorPath(err, request.inputPath), Message: err.Error()}},
			request.diagnosticFormat,
		)
		return exitFailure
	}
	return exitSuccess
}

func (env *environment) createContract(contract contracts.Contract, overwrite bool) int {
	workingDirectory := currentDirectory()
	project, err := contracts.FindProjectRoot(workingDirectory, true)
	if err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	if _, err := contracts.Create(project, contract, overwrite); err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	return exitSuccess
}

func (env *environment) listContracts() int {
	workingDirectory := currentDirectory()
	project, err := contracts.FindProjectRoot(workingDirectory, false)
	if err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	found, problems, err := contracts.List(project)
	if err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	env.writeContractTable(found)
	if len(problems) > 0 {
		env.writeDiagnostics(diagnosticsFrom(problems), "text")
		return exitFailure
	}
	return exitSuccess
}

func (env *environment) runContract(
	name string,
	overwrite bool,
	diagnosticFormat string,
	resolveRemote bool,
) int {
	workingDirectory := currentDirectory()
	project, err := contracts.FindProjectRoot(workingDirectory, false)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, diagnosticFormat,
		)
		return exitFailure
	}
	contract, err := contracts.Load(project, name)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, diagnosticFormat,
		)
		return exitFailure
	}

	schemaPath := ""
	if contract.Schema != "" {
		schemaPath = contracts.ResolvePath(project, contract.Schema)
	}
	return env.synthesize(synthesisRequest{
		inputPath:        contracts.ResolvePath(project, contract.Input),
		inputFormat:      contract.InputFormat,
		outputPath:       contracts.ResolvePath(project, contract.Output),
		outputFormat:     contract.OutputFormat,
		overwrite:        overwrite,
		diagnosticFormat: diagnosticFormat,
		projectRoot:      project,
		contractName:     contract.Name,
		addonNames:       contract.Addons,
		addonsMode:       contract.AddonsMode,
		schemaPath:       schemaPath,
		profile:          contract.Profile,
		resolveRemote:    resolveRemote,
	})
}

func (env *environment) createAddon(name string, overwrite bool) int {
	workingDirectory := currentDirectory()
	project, err := contracts.FindProjectRoot(workingDirectory, true)
	if err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	if _, err := addons.Create(project, name, overwrite); err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: errorPath(err, workingDirectory), Message: err.Error()}}, "text",
		)
		return exitFailure
	}
	return exitSuccess
}

func (env *environment) listAddons() int {
	workingDirectory := currentDirectory()
	project, err := contracts.FindProjectRoot(workingDirectory, false)
	if err != nil {
		env.writeDiagnostics([]core.Diagnostic{{Path: workingDirectory, Message: err.Error()}}, "text")
		return exitFailure
	}
	found, problems, err := addons.List(project)
	if err != nil {
		env.writeDiagnostics(
			[]core.Diagnostic{{Path: errorPath(err, workingDirectory), Message: err.Error()}}, "text",
		)
		return exitFailure
	}
	env.writeAddonTable(found)
	if len(problems) > 0 {
		env.writeDiagnostics(diagnosticsFrom(problems), "text")
		return exitFailure
	}
	return exitSuccess
}

func diagnosticsFrom(problems [][2]string) []core.Diagnostic {
	reported := make([]core.Diagnostic, 0, len(problems))
	for _, problem := range problems {
		reported = append(reported, core.Diagnostic{Path: problem[0], Message: problem[1]})
	}
	return reported
}

func (env *environment) writeContractTable(found []contracts.Contract) {
	if len(found) == 0 {
		fmt.Fprintln(env.stdout, "Nenhum contrato encontrado.")
		return
	}
	headers := []string{"NAME", "INPUT", "OUTPUT", "INPUT FORMAT", "OUTPUT FORMAT"}
	rows := make([][]string, 0, len(found))
	for _, contract := range found {
		rows = append(rows, []string{
			contract.Name,
			filepath.ToSlash(contract.Input),
			filepath.ToSlash(contract.Output),
			contract.InputFormat,
			contract.OutputFormat,
		})
	}
	widths := make([]int, len(headers))
	for index, header := range headers {
		widths[index] = len(header)
		for _, row := range rows {
			if len(row[index]) > widths[index] {
				widths[index] = len(row[index])
			}
		}
	}
	fmt.Fprintln(env.stdout, joinColumns(headers, widths))
	for _, row := range rows {
		fmt.Fprintln(env.stdout, joinColumns(row, widths))
	}
}

func joinColumns(values []string, widths []int) string {
	cells := make([]string, len(values))
	for index, value := range values {
		cells[index] = value + strings.Repeat(" ", widths[index]-len(value))
	}
	return strings.Join(cells, "  ")
}

func (env *environment) writeAddonTable(found []string) {
	if len(found) == 0 {
		fmt.Fprintln(env.stdout, "Nenhum addon encontrado.")
		return
	}
	fmt.Fprintln(env.stdout, "NAME")
	for _, name := range found {
		fmt.Fprintln(env.stdout, name)
	}
}

func (env *environment) writeDiagnostics(diagnostics []core.Diagnostic, diagnosticFormat string) {
	if diagnosticFormat == "json" {
		items := make([]any, 0, len(diagnostics))
		for _, diagnostic := range diagnostics {
			item := canonical.NewObject()
			item.Set("path", diagnostic.Path)
			item.Set("message", diagnostic.Message)
			items = append(items, item)
		}
		encoded, err := canonical.EncodeJSON(items)
		if err != nil {
			fmt.Fprintln(env.stderr, err)
			return
		}
		fmt.Fprint(env.stderr, string(encoded))
		return
	}
	for _, diagnostic := range diagnostics {
		fmt.Fprintf(env.stderr, "%s: %s\n", diagnostic.Path, diagnostic.Message)
	}
}

// errorPath prefers the path an error carries over the path of the run.
func errorPath(err error, fallback string) string {
	var addonError *addons.Error
	if errors.As(err, &addonError) && addonError.Path != "" {
		return addonError.Path
	}
	var schemaError *schemas.Error
	if errors.As(err, &schemaError) && schemaError.Path != "" {
		return schemaError.Path
	}
	return fallback
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func currentDirectory() string {
	directory, err := os.Getwd()
	if err != nil {
		return "."
	}
	return directory
}
