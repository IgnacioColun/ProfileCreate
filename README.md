# ProfileCreate — Aprovisionador Declarativo de Post-Instalación Windows

Ejecutable único de consola en **Go** (sin instalación ni dependencias externas) pensado para vivir en un **pendrive técnico** junto a perfiles declarativos en **YAML** o **JSON** (`perfil_oficina.yaml`, `perfil_clinico.yaml`, etc.).

## Qué aprovisiona de forma determinista e idempotente

1. **Sistema (`system`) y Secuencias Autoincrementales**:
   - Asignación de `hostname` con soporte para nombres fijos, **secuencias únicas persistentes en el USB** (`NOT-{SEQ:5}` -> `NOT-00001`, `NOT-00002`... o `PC-{SEQ:5}` -> `PC-00001`, reutilizando automáticamente el nombre si se re-ejecuta en el mismo equipo por MAC/Serial), plantillas `{SERIAL}` / `{MAC4}`, `@prompt` o `--hostname`.
   - Grupo de trabajo (`workgroup`), zona horaria (`timezone`), plan de energía (`power_plan`) y reinicio opcional (`reboot_at_end`).
2. **Desvinculación de nube (`cloud_unlink`)**:
   - Detiene `OneDrive.exe`, aplica política `DisableFileSyncNGSC=1` y opcionalmente desinstala `OneDriveSetup.exe`.
   - Restaura las rutas `Desktop`, `Documents`, `Pictures`, `Music` y `Videos` a `%USERPROFILE%\...` tanto en el usuario actual como en `C:\Users\Default\NTUSER.DAT` para futuros usuarios locales.
   - Oculta OneDrive del panel lateral del Explorador de Windows.
3. **Limpieza de Bloatware (`bloatware`)**:
   - Elimina paquetes `AppxPackage` y `AppxProvisionedPackage` coincidentes con la lista/comodines del perfil.
4. **Usuarios locales (`users`)**:
   - Crea o sincroniza cuentas locales sin cuenta Microsoft (contraseña fija o `@prompt`).
   - Resuelve grupos por **SID universal** (`Administrators`/`Administradores`, `Users`/`Usuarios`, `Remote Desktop Users`, `Everyone`/`Todos`, o nombres exactos) funcionando igual en Windows en español o inglés.
   - Políticas de contraseña (`password_never_expires`, `user_cannot_change_password`), `auto_logon` opcional y permisos NTFS (`icacls`) sobre carpetas locales.
5. **Red IPv4 (`network`) y Perfiles Wi-Fi (`wifi_profiles`)**:
   - Configura IP estática (`ip_address`, `prefix_length` o `subnet_mask`, `gateway`, `dns_servers`) o `dhcp` sobre el adaptador especificado o detección automática (`adapter: "auto"`).
   - Preconfigura redes Wi-Fi (`WPA2PSK`, `WPA3SAE`, `open`) vía `netsh wlan` sin escribir contraseñas en cada notebook.
6. **Carpetas compartidas locales (`shared_folders`)**:
   - Crea la carpeta local, aplica permisos NTFS + recurso compartido SMB con permisos por cuenta/grupo.
7. **Unidades de red (`network_drives`)**:
   - Mapeo persistente (`net use ... /persistent:yes`), credenciales opcionales (`cmdkey`), etiqueta en Explorador y registro opcional en `Default User\RunOnce` para cuentas nuevas.
8. **Ajustes Windows (`tweaks`)**:
   - Extensiones de archivo visibles, archivos ocultos, icono `Este equipo` en Escritorio, menú contextual clásico en Windows 11, bloqueo de apps promocionales (`DisableWindowsConsumerFeatures`), reducción de telemetría, desactivar suspensión AC, desactivar Inicio Rápido (`HiberbootEnabled=0`), `NumLock` al inicio, tema Oscuro/Claro, sincronización NTP, Escritorio Remoto (RDP) y Ping ICMPv4 en Firewall.
9. **Drivers (`drivers`) e Impresoras TCP/IP (`printers`)**:
   - Inyección masiva de drivers desde rutas relativas del pendrive (`pnputil /add-driver ... /install`).
   - Creación silenciosa de puerto TCP/IP estándar, registro de driver (`.inf` del USB o integrado) y alta de impresora + predeterminada opcional.
10. **Software (`software`) y Comandos (`post_commands`)**:
   - Instalación silenciosa de programas vía `winget_packages` o instaladores offline `.exe`/`.msi`/`.cmd` guardados en el USB (`local_installers`), más comandos personalizados `PowerShell`/`CMD`.

## Estructura recomendada en el Pendrive USB

```text
USB:\
├── ProfileCreate.exe
├── abrir_consola.cmd          (opcional: abre CMD verde/UTF-8 en el pendrive)
├── perfil_notebook.yaml       (ej. Notebooks NOT-00001..N)
├── perfil_pc_escritorio.yaml  (ej. PCs PC-00001..N)
├── perfil_oficina.yaml        (o dentro de USB:\profiles\)
├── perfil_clinico.yaml
├── perfil_recepcion.json
├── drivers\
│   └── impresoras\...
├── installers\                (instaladores offline opcionales .exe/.msi)
├── data\                      (contadores de secuencia USB e historial)
└── logs\                      (logs redactados + inventario_equipos.csv para Excel)
```

## Uso rápido en Terminal / CMD

- **Modo interactivo (estilo consola/terminal en CMD)**:
  Al abrir `ProfileCreate.exe` (o `abrir_consola.cmd`), verás el menú principal en terminal para:
  - `[1]` **Usar configuración guardada**: muestra usuarios, roles, contraseñas ocultas, permisos NTFS, red e impresoras antes de aplicar o simular (`Dry-Run`).
  - `[2]` **Ver detalle completo** de cualquier configuración guardada en el pendrive.
  - `[3]` **Crear nueva configuración** y guardarla en el USB con asistente, editor directo o clonando un perfil existente.
  - `[4]` **Editar configuración existente** directamente desde CMD (agregar/quitar usuarios, permisos NTFS, Wi-Fi, red, impresoras, tweaks, software).
  - `[5]` **Eliminar configuración** del USB.
  - `[6]` **Contadores de Hostname e Inventario USB**: ajusta el próximo número de secuencia (`NOT-`, `PC-`, etc.) y revisa los últimos equipos formateados (`logs\inventario_equipos.csv`).
  - `[D]` **Diagnóstico de Hardware**: muestra modelo, serial BIOS, CPU, RAM, espacio en `C:` e interfaces/IPs antes de aprovisionar.
  - `[R]` re-escanear el USB.
  Si falta elevación para aplicar cambios reales, solicita UAC automáticamente.

- **Crear un perfil nuevo desde asistente en CMD**:
  ```powershell
  .\ProfileCreate.exe --new-profile
  ```

- **Simulación segura sin modificar el equipo**:
  ```powershell
  .\ProfileCreate.exe --profile perfil_oficina.yaml --dry-run
  ```

- **Ejecución cero-clics totalmente automática**:
  ```powershell
  .\ProfileCreate.exe --profile perfil_oficina.yaml --auto --hostname PC-VENTAS-04
  ```

- **Validar sintaxis y esquema de todos los perfiles**:
  ```powershell
  .\ProfileCreate.exe --validate
  ```

## Compilación desde fuente

```powershell
go vet ./...
go test ./...
go build -ldflags="-s -w" -o dist\ProfileCreate.exe ./cmd/provisioner
```

## Control de versiones y Releases en GitHub

Cada push a `main` ejecuta las pruebas en Windows (`go vet` y `go test`) y compila `ProfileCreate.exe` mediante GitHub Actions (`.github/workflows/ci-release.yml`). Al crear un tag semántico (`v*`), se publica automáticamente una Release con `ProfileCreate.exe` y los perfiles de ejemplo empaquetados:

```powershell
git tag v1.0.1
git push origin v1.0.1
```

## Licencia

Distribuido bajo licencia [MIT](LICENSE).
