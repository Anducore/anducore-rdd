package providers

// Blank imports register the rclone backends RDD supports.
// Add new providers here as they are validated end-to-end.
import (
	_ "github.com/rclone/rclone/backend/drive"    // Google Drive
	_ "github.com/rclone/rclone/backend/dropbox"  // Dropbox
	_ "github.com/rclone/rclone/backend/ftp"      // FTP / FTPS
	_ "github.com/rclone/rclone/backend/local"    // local paths (testing, staging)
	_ "github.com/rclone/rclone/backend/mega"     // Mega
	_ "github.com/rclone/rclone/backend/onedrive" // OneDrive + SharePoint
	_ "github.com/rclone/rclone/backend/s3"       // S3 + compatible (MinIO, Wasabi, B2)
	_ "github.com/rclone/rclone/backend/sftp"     // SFTP
	_ "github.com/rclone/rclone/backend/smb"      // SMB / Windows shares
	_ "github.com/rclone/rclone/backend/webdav"   // WebDAV (Nextcloud, ownCloud, ...)
)
