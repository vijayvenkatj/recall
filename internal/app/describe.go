package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/vijayvenkatj/recall/internal/repository"
)

func (app *App) DescribeCommands(ctx context.Context) error {
	if app.LLMProvider == nil {
		return fmt.Errorf("configure Ollama, Gemini, or DeepSeek to use sync --ai")
	}
	var after string
	total := 0
	for {
		commands, err := app.Store.Commands.CommandsToDescribe(ctx, after, 12)
		if err != nil {
			return err
		}
		if len(commands) == 0 {
			break
		}
		var inputs []string
		size := 0
		for _, command := range commands {
			input := command
			if len(input) > 8192 {
				head := strings.ToValidUTF8(input[:4000], "")
				tail := strings.ToValidUTF8(input[len(input)-4000:], "")
				input = head + "\n[... middle omitted ...]\n" + tail
			}
			if size+len(input) > 8192 {
				break
			}
			inputs = append(inputs, input)
			size += len(input)
		}
		commands = commands[:len(inputs)]
		descriptions, err := app.LLMProvider.DescribeCommands(ctx, inputs)
		if err != nil {
			return fmt.Errorf("describing commands with %s: %w", app.LLMProvider.Name(), err)
		}
		err = app.Store.InTx(ctx, func(store *repository.Store) error {
			for i, command := range commands {
				if err := store.Commands.SaveDescription(ctx, command, descriptions[i]); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		total += len(commands)
		after = commands[len(commands)-1]
		fmt.Printf("Indexed descriptions for %d commands.\n", total)
	}
	if total == 0 {
		fmt.Println("Command descriptions are up to date.")
	}
	return nil
}
