package config

// Profile represents the root declarative post-installation configuration loaded from YAML or JSON.
type Profile struct {
	Version       string               `yaml:"version" json:"version"`
	Metadata      ProfileMeta          `yaml:"profile" json:"profile"`
	System        *SystemConfig        `yaml:"system,omitempty" json:"system,omitempty"`
	CloudUnlink   *CloudUnlinkConfig   `yaml:"cloud_unlink,omitempty" json:"cloud_unlink,omitempty"`
	Bloatware     *BloatwareConfig     `yaml:"bloatware,omitempty" json:"bloatware,omitempty"`
	Tweaks        *TweaksConfig        `yaml:"tweaks,omitempty" json:"tweaks,omitempty"`
	Users         []UserConfig         `yaml:"users,omitempty" json:"users,omitempty"`
	Network       *NetworkConfig       `yaml:"network,omitempty" json:"network,omitempty"`
	WiFiProfiles  []WiFiProfileConfig  `yaml:"wifi_profiles,omitempty" json:"wifi_profiles,omitempty"`
	SharedFolders []SharedFolderConfig `yaml:"shared_folders,omitempty" json:"shared_folders,omitempty"`
	NetworkDrives []NetworkDriveConfig `yaml:"network_drives,omitempty" json:"network_drives,omitempty"`
	Drivers       *DriversConfig       `yaml:"drivers,omitempty" json:"drivers,omitempty"`
	Printers      []PrinterConfig      `yaml:"printers,omitempty" json:"printers,omitempty"`
	Software      *SoftwareConfig      `yaml:"software,omitempty" json:"software,omitempty"`
	PostCommands  []PostCommandConfig  `yaml:"post_commands,omitempty" json:"post_commands,omitempty"`

	// SourcePath holds the absolute path from which the profile was loaded (not serialized).
	SourcePath string `yaml:"-" json:"-"`
	// BaseDir holds the directory containing the profile, used to resolve relative USB paths.
	BaseDir string `yaml:"-" json:"-"`
}

// TweaksConfig controls common Windows post-install desktop, explorer, privacy, RDP, and sleep tweaks.
type TweaksConfig struct {
	ShowFileExtensions      bool  `yaml:"show_file_extensions,omitempty" json:"show_file_extensions,omitempty"`
	ShowHiddenFiles         bool  `yaml:"show_hidden_files,omitempty" json:"show_hidden_files,omitempty"`
	ShowDesktopThisPC       bool  `yaml:"show_desktop_this_pc,omitempty" json:"show_desktop_this_pc,omitempty"`
	ClassicContextMenu      bool  `yaml:"classic_context_menu,omitempty" json:"classic_context_menu,omitempty"`
	DisableConsumerFeatures bool  `yaml:"disable_consumer_features,omitempty" json:"disable_consumer_features,omitempty"`
	DisableTelemetry        bool  `yaml:"disable_telemetry,omitempty" json:"disable_telemetry,omitempty"`
	DisableSleepAC          bool  `yaml:"disable_sleep_ac,omitempty" json:"disable_sleep_ac,omitempty"`
	DisableFastStartup      bool  `yaml:"disable_fast_startup,omitempty" json:"disable_fast_startup,omitempty"`
	NumLockOnBoot           bool  `yaml:"numlock_on_boot,omitempty" json:"numlock_on_boot,omitempty"`
	DarkMode                *bool `yaml:"dark_mode,omitempty" json:"dark_mode,omitempty"`
	SyncClockNTP            bool  `yaml:"sync_clock_ntp,omitempty" json:"sync_clock_ntp,omitempty"`
	EnableRDP               bool  `yaml:"enable_rdp,omitempty" json:"enable_rdp,omitempty"`
	AllowFirewallPing       bool  `yaml:"allow_firewall_ping,omitempty" json:"allow_firewall_ping,omitempty"`
	ApplyToDefaultUser      *bool `yaml:"apply_to_default_user,omitempty" json:"apply_to_default_user,omitempty"`
}

// WiFiProfileConfig pre-configures a wireless profile on notebooks/laptops.
type WiFiProfileConfig struct {
	SSID        string `yaml:"ssid" json:"ssid"`
	Password    string `yaml:"password,omitempty" json:"password,omitempty"`
	Security    string `yaml:"security,omitempty" json:"security,omitempty"` // WPA2PSK | WPA3SAE | open
	AutoConnect *bool  `yaml:"auto_connect,omitempty" json:"auto_connect,omitempty"`
	Hidden      bool   `yaml:"hidden,omitempty" json:"hidden,omitempty"`
}

// SoftwareConfig installs applications silently via Winget or offline installers on the USB drive.
type SoftwareConfig struct {
	WingetPackages  []string             `yaml:"winget_packages,omitempty" json:"winget_packages,omitempty"`
	LocalInstallers []LocalInstallerSpec `yaml:"local_installers,omitempty" json:"local_installers,omitempty"`
}

// LocalInstallerSpec represents an offline .exe or .msi installer stored on the USB stick.
type LocalInstallerSpec struct {
	Name string `yaml:"name" json:"name"`
	Path string `yaml:"path" json:"path"`
	Args string `yaml:"args,omitempty" json:"args,omitempty"`
}

// PostCommandConfig executes an arbitrary PowerShell or CMD step after provisioning.
type PostCommandConfig struct {
	Name  string `yaml:"name" json:"name"`
	Shell string `yaml:"shell,omitempty" json:"shell,omitempty"` // powershell | cmd
	Run   string `yaml:"run" json:"run"`
}

// ProfileMeta describes human-readable metadata shown in the console selector.
type ProfileMeta struct {
	Name        string   `yaml:"name" json:"name"`
	Description string   `yaml:"description,omitempty" json:"description,omitempty"`
	Author      string   `yaml:"author,omitempty" json:"author,omitempty"`
	Tags        []string `yaml:"tags,omitempty" json:"tags,omitempty"`
}

// SystemConfig controls hostname, workgroup, timezone, power plan, and post-run reboot.
type SystemConfig struct {
	Hostname    string `yaml:"hostname,omitempty" json:"hostname,omitempty"`
	Workgroup   string `yaml:"workgroup,omitempty" json:"workgroup,omitempty"`
	Timezone    string `yaml:"timezone,omitempty" json:"timezone,omitempty"`
	PowerPlan   string `yaml:"power_plan,omitempty" json:"power_plan,omitempty"`
	RebootAtEnd bool   `yaml:"reboot_at_end,omitempty" json:"reboot_at_end,omitempty"`
}

// CloudUnlinkConfig controls OneDrive removal/disabling and local shell folder restoration.
type CloudUnlinkConfig struct {
	DisableOneDrive        bool `yaml:"disable_onedrive" json:"disable_onedrive"`
	UninstallOneDrive      bool `yaml:"uninstall_onedrive,omitempty" json:"uninstall_onedrive,omitempty"`
	RestoreLocalFolders    bool `yaml:"restore_local_folders" json:"restore_local_folders"`
	RemoveOneDriveShortcuts bool `yaml:"remove_onedrive_shortcuts,omitempty" json:"remove_onedrive_shortcuts,omitempty"`
	ApplyToDefaultUser     *bool `yaml:"apply_to_default_user,omitempty" json:"apply_to_default_user,omitempty"`
}

// BloatwareConfig defines Appx packages and provisioned packages to remove.
type BloatwareConfig struct {
	RemoveApps        []string `yaml:"remove_apps,omitempty" json:"remove_apps,omitempty"`
	RemoveForAllUsers *bool    `yaml:"remove_for_all_users,omitempty" json:"remove_for_all_users,omitempty"`
}

// UserConfig describes a deterministic local Windows user account and its privileges.
type UserConfig struct {
	Username                 string                 `yaml:"username" json:"username"`
	FullName                 string                 `yaml:"full_name,omitempty" json:"full_name,omitempty"`
	Description              string                 `yaml:"description,omitempty" json:"description,omitempty"`
	Password                 string                 `yaml:"password,omitempty" json:"password,omitempty"`
	Groups                   []string               `yaml:"groups,omitempty" json:"groups,omitempty"`
	PasswordNeverExpires     *bool                  `yaml:"password_never_expires,omitempty" json:"password_never_expires,omitempty"`
	UserCannotChangePassword bool                   `yaml:"user_cannot_change_password,omitempty" json:"user_cannot_change_password,omitempty"`
	AccountDisabled          bool                   `yaml:"account_disabled,omitempty" json:"account_disabled,omitempty"`
	AutoLogon                bool                   `yaml:"auto_logon,omitempty" json:"auto_logon,omitempty"`
	FolderPermissions        []FolderPermissionSpec `yaml:"folder_permissions,omitempty" json:"folder_permissions,omitempty"`
}

// FolderPermissionSpec grants NTFS ACL permissions to a local path for the user.
type FolderPermissionSpec struct {
	Path            string `yaml:"path" json:"path"`
	Access          string `yaml:"access" json:"access"` // Read | Modify | FullControl
	CreateIfMissing bool   `yaml:"create_if_missing,omitempty" json:"create_if_missing,omitempty"`
}

// NetworkConfig defines IP configuration across one or more adapters.
type NetworkConfig struct {
	Interfaces []InterfaceConfig `yaml:"interfaces,omitempty" json:"interfaces,omitempty"`
}

// InterfaceConfig sets static IPv4 or DHCP settings on a matching network adapter.
type InterfaceConfig struct {
	Adapter      string   `yaml:"adapter" json:"adapter"` // Interface alias, "*", or "auto"
	Mode         string   `yaml:"mode" json:"mode"`       // static | dhcp
	IPAddress    string   `yaml:"ip_address,omitempty" json:"ip_address,omitempty"`
	PrefixLength int      `yaml:"prefix_length,omitempty" json:"prefix_length,omitempty"`
	SubnetMask   string   `yaml:"subnet_mask,omitempty" json:"subnet_mask,omitempty"`
	Gateway      string   `yaml:"gateway,omitempty" json:"gateway,omitempty"`
	DNSServers   []string `yaml:"dns_servers,omitempty" json:"dns_servers,omitempty"`
}

// SharedFolderConfig defines a local folder and SMB share with permissions.
type SharedFolderConfig struct {
	Name            string                `yaml:"name" json:"name"`
	Path            string                `yaml:"path" json:"path"`
	Description     string                `yaml:"description,omitempty" json:"description,omitempty"`
	CreateIfMissing *bool                 `yaml:"create_if_missing,omitempty" json:"create_if_missing,omitempty"`
	Permissions     []SharePermissionSpec `yaml:"permissions,omitempty" json:"permissions,omitempty"`
}

// SharePermissionSpec defines SMB/NTFS access for a local share.
type SharePermissionSpec struct {
	Account string `yaml:"account" json:"account"` // Universal alias (Users, Everyone, Administrators) or username
	Access  string `yaml:"access" json:"access"`   // Read | Change | Full
}

// NetworkDriveConfig defines a persistent SMB drive mapping.
type NetworkDriveConfig struct {
	Letter             string `yaml:"letter" json:"letter"`
	UNCPath            string `yaml:"unc_path" json:"unc_path"`
	Label              string `yaml:"label,omitempty" json:"label,omitempty"`
	Username           string `yaml:"username,omitempty" json:"username,omitempty"`
	Password           string `yaml:"password,omitempty" json:"password,omitempty"`
	Persistent         *bool  `yaml:"persistent,omitempty" json:"persistent,omitempty"`
	RegisterForNewUser bool   `yaml:"register_for_new_users,omitempty" json:"register_for_new_users,omitempty"`
}

// DriversConfig specifies folders or INF files on the USB drive to install via pnputil.
type DriversConfig struct {
	Paths     []string `yaml:"paths,omitempty" json:"paths,omitempty"`
	Recursive *bool    `yaml:"recursive,omitempty" json:"recursive,omitempty"`
}

// PrinterConfig specifies silent TCP/IP port and printer driver installation.
type PrinterConfig struct {
	Name       string `yaml:"name" json:"name"`
	PortName   string `yaml:"port_name,omitempty" json:"port_name,omitempty"`
	IPAddress  string `yaml:"ip_address" json:"ip_address"`
	PortNumber int    `yaml:"port_number,omitempty" json:"port_number,omitempty"`
	DriverName string `yaml:"driver_name" json:"driver_name"`
	InfPath    string `yaml:"inf_path,omitempty" json:"inf_path,omitempty"`
	Shared     bool   `yaml:"shared,omitempty" json:"shared,omitempty"`
	ShareName  string `yaml:"share_name,omitempty" json:"share_name,omitempty"`
	SetDefault bool   `yaml:"set_default,omitempty" json:"set_default,omitempty"`
}
