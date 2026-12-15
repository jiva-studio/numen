package modelcalls_test

import (
	"errors"
	"testing"

	connectiondomain "github.com/jiva-studio/numen/libs/core/kernel/domain/connection"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/modelcalls/modelcalltest"
)

func TestTheRowsListFailsWhenTheRowsCannotBeRead(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unreadable := errors.New("the settings are unreadable")
	s.world.Rows.Err = unreadable

	rows, err := newRows(s.world, &listedOptions{}).ListRows(consumerID, modelcalltest.CompleteOperation)

	if !errors.Is(err, unreadable) || rows != nil {
		t.Errorf("ListRows = %+v, %v, want the failure to read the rows", rows, err)
	}
}

func TestTheRowsListOmitsAMissingConnectionAndKeepsTheRowsAfterIt(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	s.world.Rows.Set(consumerID, modelcalltest.CompleteOperation,
		connectiondomain.Row{ConnectionID: "c0000dead"}, modelcalltest.CreateRow(s.two, "m"))

	rows, err := newRows(s.world, &listedOptions{}).ListRows(consumerID, modelcalltest.CompleteOperation)

	if err != nil || len(rows) != 1 || rows[0].ConnectionName != "Second" {
		t.Errorf("ListRows = %+v, %v, want the second connection alone", rows, err)
	}
}

func TestTheRowsListFailsWhenAConnectionCannotBeRead(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unreadable := errors.New("the connections are unreadable")
	resolve := func(string) (connectiondomain.Resolution, error) { return connectiondomain.Resolution{}, unreadable }
	listing := modelcalls.NewRows(resolve, s.world.Rows.ListRows, nil)

	rows, err := listing.ListRows(consumerID, modelcalltest.CompleteOperation)

	if !errors.Is(err, unreadable) || rows != nil {
		t.Errorf("ListRows = %+v, %v, want the failure to read the connection", rows, err)
	}
}

func TestTheValuesOfARowFieldFailWhenTheRowsCannotBeRead(t *testing.T) {
	s := newSetup(t, modelcalltest.CompleteOperation)
	unreadable := errors.New("the settings are unreadable")
	s.world.Rows.Err = unreadable
	var asked listedOptions

	_, err := newRows(s.world, &asked).ListRowOptions(t.Context(), consumerID, modelcalltest.CompleteOperation, s.one.ID, "model", nil)

	if !errors.Is(err, unreadable) || asked.connectionID != "" {
		t.Errorf("err = %v, asked %+v, want the failure to read the rows and no provider asked", err, asked)
	}
}
