package access

import "slices"

// Subject is the signed-in user as far as permissions are concerned.
type Subject struct {
	UserID int64
	Groups []string
	Admin  bool
}

func New(userID int64, groups []string, adminGroup string) Subject {
	return Subject{UserID: userID, Groups: groups, Admin: adminGroup != "" && slices.Contains(groups, adminGroup)}
}

func (s Subject) InGroup(group string) bool {
	return group != "" && slices.Contains(s.Groups, group)
}

func (s Subject) CanCreateTemplates() bool {
	return s.Admin
}

func (s Subject) CanManageTemplate(ownerGroup string) bool {
	return s.Admin || s.InGroup(ownerGroup)
}

// CanRequest is true for admins, the owner group, and members of an allowed group;
// an empty allow-list opens the template to every signed-in user.
func (s Subject) CanRequest(ownerGroup string, allowed []string) bool {
	if s.CanManageTemplate(ownerGroup) || len(allowed) == 0 {
		return true
	}
	return slices.ContainsFunc(allowed, s.InGroup)
}

// CanActOnRequest covers viewing, removing, cancelling and changing the expiry.
func (s Subject) CanActOnRequest(requesterID int64, ownerGroup string) bool {
	return s.UserID == requesterID || s.CanManageTemplate(ownerGroup)
}

func (s Subject) CanManageSettings() bool {
	return s.Admin
}
