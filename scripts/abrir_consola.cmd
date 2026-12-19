@echo off
title ZERO-CLIC // TERMINAL DE APROVISIONAMIENTO TI
chcp 65001 >nul
color 0A
cd /d "%~dp0"
"%~dp0provisioner.exe" %*
