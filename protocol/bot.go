package protocol

import (
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/1buran/ghost-messenger/domain"
)

const (
	maxBotCommandArg  = 64
	maxBotCommandDesc = 1024
	maxBotRoomLength  = 256
)

// ValidBotManifest reports the first validation error of m, or nil when m is a
// well-formed command menu. It is shared by the client that receives a
// manifest and by the contacts snapshot that replicates it.
func ValidBotManifest(m *GhostBotManifest) error {
	if m == nil {
		return errors.New("bot manifest is nil")
	}
	commands := m.GetCommands()
	if len(commands) == 0 {
		return errors.New("bot manifest has no commands")
	}
	if len(commands) > domain.MaxBotCommands {
		return fmt.Errorf("bot manifest has too many commands: %d, max %d", len(commands), domain.MaxBotCommands)
	}
	if len(m.GetRoom()) > maxBotRoomLength {
		return fmt.Errorf("bot manifest room is too long: %d bytes, max %d", len(m.GetRoom()), maxBotRoomLength)
	}

	seen := make(map[string]struct{}, len(commands))
	for i, cmd := range commands {
		if cmd == nil {
			return fmt.Errorf("bot manifest command %d is nil", i)
		}
		name := cmd.GetName()
		if !domain.IsBotCommandName(name) {
			return fmt.Errorf("bot manifest command %d has an invalid name %q", i, name)
		}
		if _, ok := seen[name]; ok {
			return fmt.Errorf("bot manifest command %q is duplicated", name)
		}
		seen[name] = struct{}{}

		if len(cmd.GetArg()) > maxBotCommandArg {
			return fmt.Errorf("bot manifest command %q arg is too long: %d bytes, max %d", name, len(cmd.GetArg()), maxBotCommandArg)
		}
		if len(cmd.GetDesc()) > maxBotCommandDesc {
			return fmt.Errorf("bot manifest command %q description is too long: %d bytes, max %d", name, len(cmd.GetDesc()), maxBotCommandDesc)
		}
		if err := validateBotCommandType(cmd.GetType()); err != nil {
			return fmt.Errorf("bot manifest command %q: %w", name, err)
		}
		if err := validateBotCommandAccess(cmd.GetAccess()); err != nil {
			return fmt.Errorf("bot manifest command %q: %w", name, err)
		}
	}
	return nil
}

// validateBotCommandType rejects MANIFEST: it is a frame type, not a command the
// client can send from the menu.
func validateBotCommandType(t GhostBot_Type) error {
	switch t {
	case GhostBot_CUSTOM,
		GhostBot_START,
		GhostBot_STOP,
		GhostBot_SUBSCRIBE,
		GhostBot_UNSUBSCRIBE,
		GhostBot_SUBSCRIPTIONS,
		GhostBot_HELP,
		GhostBot_UPDATE:
		return nil
	case GhostBot_MANIFEST:
		return errors.New("frame type MANIFEST is not a command")
	default:
		return fmt.Errorf("unknown type %d", t)
	}
}

// validateBotCommandAccess accepts only the access levels a client can render.
func validateBotCommandAccess(a GhostBotManifest_Access) error {
	switch a {
	case GhostBotManifest_PUBLIC, GhostBotManifest_ADMIN:
		return nil
	default:
		return fmt.Errorf("unknown access %d", a)
	}
}

// MarshalBotManifest returns the wire encoding of m: the form stored in the
// contact spec field and rendered by the bot menu.
func MarshalBotManifest(m *GhostBotManifest) ([]byte, error) {
	if err := ValidBotManifest(m); err != nil {
		return nil, err
	}
	data, err := proto.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal the bot manifest: %w", err)
	}
	return data, nil
}

// UnmarshalBotManifest decodes and validates a stored bot manifest.
func UnmarshalBotManifest(data []byte) (*GhostBotManifest, error) {
	if len(data) == 0 {
		return nil, errors.New("bot manifest is empty")
	}

	manifest := new(GhostBotManifest)
	if err := proto.Unmarshal(data, manifest); err != nil {
		return nil, fmt.Errorf("failed to unmarshal the bot manifest: %w", err)
	}
	if err := ValidBotManifest(manifest); err != nil {
		return nil, err
	}
	return manifest, nil
}
