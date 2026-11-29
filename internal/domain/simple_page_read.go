package domain

import "context"

// ensure creates the module's data items (Task 4 fills pages.list).
func (s *SimplePageService) ensure(context.Context) error { return nil }

// changed runs after a change to what is live (Task 4: pages.list, the bot menu).
func (s *SimplePageService) changed(context.Context) error { return nil }
