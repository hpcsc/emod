package cli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"

	"github.com/hpcsc/emod/internal/ai/suggest"
	"github.com/hpcsc/emod/internal/formatter"
	"github.com/hpcsc/emod/internal/inplace"
	"github.com/hpcsc/emod/internal/llm"
	"github.com/hpcsc/emod/internal/llm/config"
	"github.com/hpcsc/emod/internal/oracle"
)

type AISpecsOption func(*aiSpecsOptions)

type aiSpecsOptions struct {
	apply  bool
	format string
}

func WithApply(apply bool) AISpecsOption {
	return func(o *aiSpecsOptions) {
		o.apply = apply
	}
}

func WithFormat(format string) AISpecsOption {
	return func(o *aiSpecsOptions) {
		o.format = format
	}
}

func RunAISpecs(ctx context.Context, path string, slices []string, attempts int, loadConfig func() (config.Config, error), connect func(context.Context, config.Config) (llm.Model, error), opts ...AISpecsOption) error {
	settings := aiSpecsOptions{format: "text"}
	for _, opt := range opts {
		opt(&settings)
	}
	if settings.format != "text" && settings.format != "json" {
		return &LintError{
			Message:  fmt.Sprintf("unsupported format %q; supported formats: text, json", settings.format),
			ExitCode: 1,
			Cause:    ErrUnsupportedFormat,
		}
	}
	asJSON := settings.format == "json"

	cfg, err := loadConfig()
	if errors.Is(err, config.ErrNotConfigured) {
		if asJSON {
			return printSpecsDocument(setupDocument{Setup: aiSetup})
		}
		fmt.Println(aiSetup)
		return nil
	}
	if err != nil {
		return err
	}

	source, err := readSourceFile("ai specs", path)
	if err != nil {
		return err
	}
	parsed, diagnostics := oracle.Parse(source, path)
	if len(diagnostics) > 0 {
		return formatText(diagnostics)
	}
	if attempts < 1 {
		return &LintError{Message: fmt.Sprintf("--attempts must be at least 1, got %d", attempts), ExitCode: 1}
	}
	if settings.apply && formatter.Format(parsed) != source {
		return &LintError{Message: fmt.Sprintf("%s is not formatted, so --apply writes nothing. Run emod fmt %s first.", path, path), ExitCode: 1}
	}

	notice := cfg.TestedTierNotice()
	var progress []suggest.Option
	if !asJSON {
		if notice != "" {
			fmt.Println(notice)
		}
		progress = append(progress, suggest.WithProgress(printSpecsAttempt))
	}

	model, err := connect(ctx, cfg)
	if err != nil {
		return err
	}

	result, err := suggest.Specs(ctx, model, cfg.Effort, suggest.Request{
		Source:              source,
		Filename:            path,
		Slices:              slices,
		MaxAttemptsPerSlice: attempts,
	}, progress...)
	if errors.Is(err, suggest.ErrUnknownSlice) {
		return err
	}

	if !asJSON && err == nil && len(result.Slices) == 0 {
		if len(slices) == 0 {
			fmt.Printf("No slice of %s has a gap, so emod makes no model call.\n", path)
		} else {
			fmt.Println("No slice that --slice names has a gap, so emod makes no model call.")
		}
		return nil
	}

	var document specsDocument
	if asJSON {
		var documentErr error
		if document, documentErr = specsDocumentOf(result, notice); documentErr != nil {
			return documentErr
		}
	}

	written := false
	if settings.apply && result.Source != "" {
		switch writeErr := replaceFile(path, source, result.Source); {
		case writeErr == nil:
			written = true
		case err != nil:
			err = fmt.Errorf("%w\n%s", err, writeErr)
		default:
			err = writeErr
		}
	}

	if asJSON {
		document.Written = written
		if err != nil {
			document.Error = err.Error()
		}
		if printErr := printSpecsDocument(document); printErr != nil {
			return printErr
		}
	} else {
		printSpecsResult(result)
		if written {
			fmt.Printf("Wrote the suggestions into %s.\n", path)
		} else if !settings.apply && result.Source != "" {
			fmt.Println("Run again with --apply to write them.")
		}
	}
	if err != nil {
		return err
	}
	if notConverged := notConvergedCount(result); notConverged > 0 {
		return &LintError{Message: notConvergedMessage(notConverged), ExitCode: 1}
	}
	return nil
}

func printSpecsResult(result suggest.Result) {
	suggestions := 0
	for _, slice := range result.Slices {
		if slice.Converged {
			suggestions += len(slice.Specs)
			continue
		}
		fmt.Printf("\nslice %q has no suggestion after %s. The last attempt has these diagnostics:\n", slice.Name, attemptCount(slice.Attempts))
		for _, entry := range slice.Diagnostics {
			fmt.Printf("  %s\n", entry)
		}
	}
	if result.Diff != "" {
		fmt.Printf("\n%s", result.Diff)
	}
	fmt.Println()
	printTokens(result.Usage)
	fmt.Printf("%s.\n", suggestionCount(suggestions))
}

func replaceFile(path, old, new string) error {
	failed := func(err error) error {
		var pathErr *fs.PathError
		if errors.As(err, &pathErr) {
			err = pathErr.Err
		}
		return fmt.Errorf("writing %s: %w", path, err)
	}

	file, err := os.OpenFile(path, os.O_RDWR, 0)
	if err != nil {
		return failed(err)
	}
	defer file.Close()

	if err := inplace.Replace(file, old, new); err != nil {
		if errors.Is(err, inplace.ErrChanged) {
			return &LintError{Message: fmt.Sprintf("%s changed after emod read it, so --apply writes nothing. Run the command again.", path), ExitCode: 1}
		}
		return failed(err)
	}
	if err := file.Close(); err != nil {
		return failed(err)
	}
	return nil
}

func printSpecsAttempt(attempt suggest.Attempt) {
	if attempt.Number == 1 {
		fmt.Printf("slice %q: %s\n", attempt.Slice, gapCount(attempt.GapCount))
	}
	if attempt.UnusableReason != "" {
		fmt.Printf("  attempt %d: %s\n", attempt.Number, attempt.UnusableReason)
		return
	}

	added := "no diagnostic"
	if len(attempt.Added) > 0 {
		added = diagnosticCount(len(attempt.Added))
	}
	fmt.Printf("  attempt %d: closes %s, adds %s\n", attempt.Number, gapCount(attempt.Closed), added)
}

func gapCount(count int) string {
	if count == 1 {
		return "1 gap"
	}
	return fmt.Sprintf("%d gaps", count)
}

func attemptCount(count int) string {
	if count == 1 {
		return "1 attempt"
	}
	return fmt.Sprintf("%d attempts", count)
}

func suggestionCount(count int) string {
	if count == 1 {
		return "1 suggestion"
	}
	return fmt.Sprintf("%d suggestions", count)
}

func notConvergedCount(result suggest.Result) int {
	count := 0
	for _, slice := range result.Slices {
		if !slice.Converged {
			count++
		}
	}
	return count
}

func notConvergedMessage(count int) string {
	if count == 1 {
		return "AI did not converge for 1 slice, so emod suggests no spec for it"
	}
	return fmt.Sprintf("AI did not converge for %d slices, so emod suggests no spec for them", count)
}
