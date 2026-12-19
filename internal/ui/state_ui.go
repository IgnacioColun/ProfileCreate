package ui

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/informatica/zeroclic/internal/state"
	"github.com/informatica/zeroclic/internal/sys"
)

// RunSequencesAndInventoryMenu lets the technician inspect/adjust autoincremental USB hostname counters
// and view recent provisioned machines recorded on the USB drive.
func RunSequencesAndInventoryMenu(c *Console, store *state.Store, baseDir string) {
	if store == nil {
		return
	}
	for {
		c.ClearScreen()
		fmt.Fprintln(c.Out, c.boxTop())
		hdr := "  CONTADORES DE HOSTNAME E INVENTARIO USB"
		fmt.Fprintln(c.Out, c.boxRow(hdr, c.Bold(c.Cyan(hdr))))
		fmt.Fprintln(c.Out, c.boxBot())

		fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[SEC ]"), c.Bold("CONTADORES ACTIVOS EN EL PENDRIVE"))
		fmt.Fprintln(c.Out, c.hline())
		if len(store.Sequences) == 0 {
			fmt.Fprintf(c.Out, "  %s Aún no hay prefijos registrados. Usa {SEQ:5} en hostname\n", c.Dim("-"))
			fmt.Fprintf(c.Out, "  %s (ej. NOT-{SEQ:5} -> NOT-00001, PC-{SEQ:5} -> PC-00001).\n", c.Dim(" "))
		} else {
			keys := make([]string, 0, len(store.Sequences))
			for k := range store.Sequences {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				n := store.Sequences[k]
				displayPrefix := k
				if k == "__DEFAULT__" {
					displayPrefix = "(sin prefijo)"
				}
				fmt.Fprintf(c.Out, "  %-18s -> próximo: %s (%05d)\n",
					c.Cyan(displayPrefix), c.Matrix(fmt.Sprintf("%d", n)), n)
			}
		}

		fmt.Fprintf(c.Out, "\n%s %s\n", c.Matrix("[INV ]"), c.Bold("ÚLTIMOS EQUIPOS APROVISIONADOS"))
		fmt.Fprintln(c.Out, c.hline())
		if len(store.Machines) == 0 {
			fmt.Fprintf(c.Out, "  %s Sin registros todavía.\n", c.Dim("-"))
		} else {
			start := len(store.Machines) - 6
			if start < 0 {
				start = 0
			}
			for _, m := range store.Machines[start:] {
				fmt.Fprintf(c.Out, "  %-16s %-13s %-14s [%s]\n",
					truncateRunes(m.Timestamp, 16),
					c.Matrix(truncateRunes(m.NewHost, 13)),
					truncateRunes(m.Serial, 14),
					truncateRunes(m.Status, 8),
				)
			}
		}
		fmt.Fprintf(c.Out, "  %s %s\n", c.Dim("CSV:"), compactPathEnd(filepath.Join(baseDir, "logs", "inventario_equipos.csv"), 62))
		fmt.Fprintln(c.Out, c.hline())
		fmt.Fprintf(c.Out, "  %s Ajustar próximo número para prefijo   %s Volver\n\n", c.Cyan("[A]"), c.Dim("[0]"))

		ans, err := c.ReadPrompt("contadores")
		if err != nil || strings.TrimSpace(ans) == "0" || strings.EqualFold(strings.TrimSpace(ans), "q") {
			return
		}
		if strings.EqualFold(strings.TrimSpace(ans), "a") {
			pref, _ := c.ReadLine(c.Cyan("  Prefijo exacto (ej. NOT- o PC-): "))
			pref = strings.ToUpper(strings.TrimSpace(pref))
			if pref == "" {
				continue
			}
			numStr, _ := c.ReadLine(c.Cyan(fmt.Sprintf("  Próximo número para %s (ej. 15): ", pref)))
			n, convErr := strconv.Atoi(strings.TrimSpace(numStr))
			if convErr != nil || n < 1 {
				fmt.Fprintln(c.Out, c.Yellow("  [!] Ingresa un entero >= 1."))
				c.WaitForExit()
				continue
			}
			if err := store.SetNextNumber(pref, n); err != nil {
				fmt.Fprintf(c.Out, "  %s %v\n", c.Red("[!ERR]"), err)
			} else {
				fmt.Fprintf(c.Out, "  %s %s continuará en %d\n", c.Matrix("[+OK]"), pref, n)
			}
			c.WaitForExit()
		}
	}
}

// ShowHardwareDiagnostics queries live hardware, disk, CPU, RAM, and network state and renders it in CMD.
func ShowHardwareDiagnostics(ctx context.Context, c *Console, s sys.System) {
	c.ClearScreen()
	fmt.Fprintln(c.Out, c.boxTop())
	hdr := "  DIAGNÓSTICO DE HARDWARE Y RED DEL EQUIPO"
	fmt.Fprintln(c.Out, c.boxRow(hdr, c.Bold(c.Cyan(hdr))))
	fmt.Fprintln(c.Out, c.boxBot())
	fmt.Fprintln(c.Out, c.Dim("  Consultando sensores WMI/CIM del equipo..."))

	diag, err := sys.CollectHardwareDiag(ctx, s)
	if err != nil {
		fmt.Fprintf(c.Out, "\n  %s %v\n", c.Red("[!ERR]"), err)
		c.WaitForExit()
		return
	}

	kindLabel := "PC Escritorio / Estación"
	if diag.PCSystemType == 2 {
		kindLabel = "Notebook / Equipo Portátil"
	}
	host, _ := s.GetHostname()

	fmt.Fprintln(c.Out)
	fmt.Fprintln(c.Out, c.hline())
	fmt.Fprintf(c.Out, "  Tipo       : %s\n", c.Cyan(kindLabel))
	fmt.Fprintf(c.Out, "  Equipo     : %s\n", c.Matrix(host))
	fmt.Fprintf(c.Out, "  Fabricante : %s  |  Modelo: %s\n", fallbackDash(diag.Manufacturer), fallbackDash(diag.Model))
	fmt.Fprintf(c.Out, "  Serial BIOS: %s\n", c.Cyan(fallbackDash(diag.Serial)))
	fmt.Fprintf(c.Out, "  CPU        : %s\n", truncateRunes(fallbackDash(diag.CPU), 56))
	fmt.Fprintf(c.Out, "  Memoria RAM: %.1f GB\n", diag.RAMGB)
	fmt.Fprintf(c.Out, "  Disco C:   : %.1f GB libres / %.1f GB totales\n", diag.DiskFreeGB, diag.DiskTotalGB)
	fmt.Fprintln(c.Out, c.hline())
	fmt.Fprintf(c.Out, "%s %s\n", c.Matrix("[NET ]"), c.Bold("ADAPTADORES DE RED FÍSICOS"))
	if len(diag.Adapters) == 0 {
		fmt.Fprintf(c.Out, "  %s\n", c.Dim("No se detectaron adaptadores físicos"))
	} else {
		for _, ad := range diag.Adapters {
			fmt.Fprintf(c.Out, "  %-18s %-12s %-17s %s\n",
				truncateRunes(ad.Name, 18),
				ad.Status,
				ad.MAC,
				c.Cyan(ad.IPv4),
			)
		}
	}
	fmt.Fprintln(c.Out, c.hline())
	c.WaitForExit()
}
