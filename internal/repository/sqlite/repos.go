package sqlite

import "icesvc/internal/repository"

// NewRepos 装配全部仓储接口实现。
func NewRepos(st *Store) repository.Repos {
	return repository.Repos{
		Lines:        NewLineRepo(st),
		Sections:     NewSectionRepo(st),
		Circuits:     NewCircuitRepo(st),
		Stations:     NewStationRepo(st),
		Rules:        NewRuleRepo(st),
		Observations: NewObservationRepo(st),
		Warnings:     NewWarningRepo(st),
		Devices:      NewDeviceRepo(st),
		Tickets:      NewTicketRepo(st),
		Measures:     NewMeasureRepo(st),
		Batches:      NewBatchRepo(st),
		Readings:     NewReadingRepo(st),
		Permits:      NewPermitRepo(st),
		Restorations: NewRestorationRepo(st),
		Idem:         NewIdemRepo(st),
		Jobs:         NewJobRepo(st),
		Tx:           st,
	}
}
