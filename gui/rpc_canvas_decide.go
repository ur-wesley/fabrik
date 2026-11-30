package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

func (s *CanvasService) UpsertDecision(thoughtID string, in CanvasDecisionInput) (*CanvasDecision, error) {
	d, err := canvasapi.UpsertDecision(thoughtID, in)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *CanvasService) GetDecision(thoughtID string) (*CanvasDecision, error) {
	d, err := canvasapi.GetDecision(thoughtID)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *CanvasService) DeleteDecision(thoughtID string) error {
	return canvasapi.DeleteDecision(thoughtID)
}

func (s *CanvasService) DecideClassify(thoughtID string) (*CanvasDecideClassifyOut, error) {
	out, err := canvasapi.DecideClassify(thoughtID)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) DecideClassifyWithModel(thoughtID, modelOverride string) (*CanvasDecideClassifyOut, error) {
	out, err := canvasapi.DecideClassifyWithModel(thoughtID, modelOverride)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) DecideScoreOptions(thoughtID, modelKey, optionsJSON string) (*CanvasDecideScoreSuggest, error) {
	out, err := canvasapi.DecideScoreOptions(thoughtID, modelKey, optionsJSON)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) GetConfig() (*CanvasConfigPublic, error) {
	out, err := canvasapi.GetCanvasConfig()
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) SaveConfig(req CanvasSaveConfigRequest) (*CanvasConfigPublic, error) {
	out, err := canvasapi.SaveCanvasConfig(req)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) ResetConfig() (*CanvasConfigPublic, error) {
	out, err := canvasapi.ResetCanvasConfig()
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) CompressionStatus() (*CanvasCompressionStatus, error) {
	out := canvasapi.GetCompressionStatus()
	return &out, nil
}

func (s *CanvasService) TestDecisionModel(modelKey string) (*CanvasDecisionModelTest, error) {
	out, err := canvasapi.TestDecisionModel(modelKey)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

func (s *CanvasService) DecideUpsert(
	thoughtID, reversibility string,
	confidence int,
	wbJSON, criteriaJSON, optionsJSON string,
) (*CanvasDecision, error) {
	d, err := canvasapi.DecideUpsert(thoughtID, reversibility, confidence, wbJSON, criteriaJSON, optionsJSON)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *CanvasService) DecideCommit(
	thoughtID, selectedBranchID, disagreeAndCommit, decidedBy, decidedAt string,
) (*CanvasDecideCommitOut, error) {
	res, err := canvasapi.DecideCommit(thoughtID, selectedBranchID, disagreeAndCommit, decidedBy, decidedAt)
	if err != nil {
		return nil, err
	}
	return &res, nil
}
