package app

import "laytrace/internal/changerules"

func loadChangeRules(options ReportOptions) (*changerules.Rules, error) {
	if options.ChangeRulesPath == "" {
		return nil, nil
	}
	file, err := openReportInput(options.ChangeRulesPath, "change rules", options.Output, options.Sidecars.Graph, options.Sidecars.Cost)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return changerules.Read(file)
}
