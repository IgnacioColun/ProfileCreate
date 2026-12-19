@echo off
title ProfileCreate // Terminal de Aprovisionamiento Windows
chcp 65001 >nul
color 0A
cd /d "%~dp0"
"%~dp0ProfileCreate.exe" %*
