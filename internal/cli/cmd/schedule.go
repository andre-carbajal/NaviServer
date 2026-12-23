package cmd

import (
	"fmt"
	"strconv"

	"github.com/spf13/cobra"
)

var scheduleCmd = &cobra.Command{
	Use:   "schedule",
	Short: "Manage server schedules",
	RunE: func(cmd *cobra.Command, args []string) error {
		return cmd.Help()
	},
}

var scheduleListCmd = &cobra.Command{
	Use:   "list <server-id>",
	Short: "List schedules for a server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleScheduleList(args[0])
	},
}

var scheduleRunCmd = &cobra.Command{
	Use:   "run <server-id> <schedule-id>",
	Short: "Trigger a schedule immediately",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleScheduleRun(args[0], args[1])
	},
}

var scheduleDeleteCmd = &cobra.Command{
	Use:   "delete <server-id> <schedule-id>",
	Short: "Delete a schedule",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		return handleScheduleDelete(args[0], args[1])
	},
}

func handleScheduleList(serverID string) error {
	schedules, err := Client.ListSchedules(serverID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(schedules)
	}
	if len(schedules) == 0 {
		fmt.Println("No schedules found.")
		return nil
	}
	rows := make([][]string, 0, len(schedules))
	for _, s := range schedules {
		rows = append(rows, []string{
			s.ID,
			s.Name,
			s.CronExpression,
			strconv.FormatBool(s.Enabled),
			s.LastStatus,
		})
	}
	printTable([]string{"ID", "NAME", "CRON", "ENABLED", "LAST STATUS"}, rows)
	return nil
}

func handleScheduleRun(serverID, scheduleID string) error {
	run, err := Client.RunSchedule(serverID, scheduleID)
	if err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(run)
	}
	fmt.Printf("Schedule %s triggered (run ID: %s, status: %s)\n", scheduleID, run.ID, run.Status)
	return nil
}

func handleScheduleDelete(serverID, scheduleID string) error {
	if err := Client.DeleteSchedule(serverID, scheduleID); err != nil {
		return err
	}
	if isJSONOutput() {
		return printJSON(map[string]any{"deleted": true, "server_id": serverID, "schedule_id": scheduleID})
	}
	fmt.Printf("Schedule %s deleted.\n", scheduleID)
	return nil
}

func init() {
	scheduleCmd.AddCommand(scheduleListCmd)
	scheduleCmd.AddCommand(scheduleRunCmd)
	scheduleCmd.AddCommand(scheduleDeleteCmd)
	RootCmd.AddCommand(scheduleCmd)
}
