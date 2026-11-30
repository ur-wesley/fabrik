package main

import "github.com/ur-wesley/fabrik/cli/canvasapi"

// --- Drop items -------------------------------------------------------------

func (s *SchedulerService) CreateDropItem(projectID string, in CanvasDropItemInput) (*CanvasDropItem, error) {
	d, err := canvasapi.CreateDropItem(projectID, in)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *SchedulerService) GetDropItem(id string) (*CanvasDropItem, error) {
	d, err := canvasapi.GetDropItem(id)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *SchedulerService) ListDropItems(projectID string) ([]CanvasDropItem, error) {
	out, err := canvasapi.ListDropItems(projectID)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *SchedulerService) ListDropItemsByBoard(boardID string) ([]CanvasDropItem, error) {
	out, err := canvasapi.ListDropItemsByBoard(boardID)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *SchedulerService) UpdateDropItem(id string, in CanvasDropItemInput) (*CanvasDropItem, error) {
	d, err := canvasapi.UpdateDropItem(id, in)
	if err != nil {
		return nil, err
	}
	return &d, nil
}

func (s *SchedulerService) DeleteDropItem(id string) error {
	return canvasapi.DeleteDropItem(id)
}

// --- Outcomes ---------------------------------------------------------------

func (s *SchedulerService) CreateOutcome(boardID string, in CanvasOutcomeInput) (*CanvasOutcome, error) {
	o, err := canvasapi.CreateOutcome(boardID, in)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *SchedulerService) GetOutcome(id string) (*CanvasOutcome, error) {
	o, err := canvasapi.GetOutcome(id)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *SchedulerService) ListOutcomes(boardID string) ([]CanvasOutcome, error) {
	out, err := canvasapi.ListOutcomes(boardID)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *SchedulerService) UpdateOutcome(id string, in CanvasOutcomeInput) (*CanvasOutcome, error) {
	o, err := canvasapi.UpdateOutcome(id, in)
	if err != nil {
		return nil, err
	}
	return &o, nil
}

func (s *SchedulerService) DeleteOutcome(id string) error {
	return canvasapi.DeleteOutcome(id)
}

// --- Queue jobs -------------------------------------------------------------

func (s *SchedulerService) CreateQueueJob(boardID string, in CanvasQueueJobInput) (*CanvasQueueJob, error) {
	q, err := canvasapi.CreateQueueJob(boardID, in)
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *SchedulerService) GetQueueJob(id string) (*CanvasQueueJob, error) {
	q, err := canvasapi.GetQueueJob(id)
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *SchedulerService) ListQueueJobs(boardID string) ([]CanvasQueueJob, error) {
	out, err := canvasapi.ListQueueJobs(boardID)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *SchedulerService) UpdateQueueJob(id string, in CanvasQueueUpdate) (*CanvasQueueJob, error) {
	q, err := canvasapi.UpdateQueueJob(id, in)
	if err != nil {
		return nil, err
	}
	return &q, nil
}

func (s *SchedulerService) DeleteQueueJob(id string) error {
	return canvasapi.DeleteQueueJob(id)
}

func (s *SchedulerService) ReorderQueueJobs(boardID string, orderedIDs []string) ([]CanvasQueueJob, error) {
	out, err := canvasapi.ReorderQueueJobs(boardID, orderedIDs)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

// --- Improve items ----------------------------------------------------------

func (s *SchedulerService) CreateImproveItem(boardID string, in CanvasImproveInput) (*CanvasImproveItem, error) {
	it, err := canvasapi.CreateImproveItem(boardID, in)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *SchedulerService) GetImproveItem(id string) (*CanvasImproveItem, error) {
	it, err := canvasapi.GetImproveItem(id)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *SchedulerService) ListImproveItems(boardID string) ([]CanvasImproveItem, error) {
	out, err := canvasapi.ListImproveItems(boardID)
	if err != nil {
		return nil, err
	}
	return nonNilSlice(out), nil
}

func (s *SchedulerService) UpdateImproveItem(id string, in CanvasImproveInput) (*CanvasImproveItem, error) {
	it, err := canvasapi.UpdateImproveItem(id, in)
	if err != nil {
		return nil, err
	}
	return &it, nil
}

func (s *SchedulerService) DeleteImproveItem(id string) error {
	return canvasapi.DeleteImproveItem(id)
}
