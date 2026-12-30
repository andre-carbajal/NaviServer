package upload

// CompleteWithFinalizer lets a caller route a server-file upload to an
// assigned executor while retaining the manager's ownership and status flow.
func (m *Manager) CompleteWithFinalizer(id, userID string, finalizer Finalizer) (View, error) {
	if finalizer == nil {
		return View{}, ErrInvalidRequest
	}
	return m.complete(id, userID, finalizer)
}
