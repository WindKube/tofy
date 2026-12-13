package jobs

import "app/actions"

var All = []any{
	actions.OpenPR{},
	actions.Remove{},
	actions.Reconcile{},
	actions.SendNotification{},
}
