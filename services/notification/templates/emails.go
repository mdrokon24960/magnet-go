// Package templates holds all transactional email HTML templates.
package templates

// WelcomeData is the data bag for the welcome/registration email.
type WelcomeData struct {
	Username   string
	Email      string
	AppName    string
	AppBaseURL string
}

// LoginAlertData is the data bag for the login-notification email.
type LoginAlertData struct {
	Username  string
	Email     string
	LoginTime string
	AppName   string
}

// RoleAssignedData is the data bag for the role-assigned notification email.
type RoleAssignedData struct {
	Username string
	Email    string
	Role     string
	AppName  string
}

// Welcome is an HTML email sent when a user registers.
const Welcome = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Welcome to {{.AppName}}</title>
<style>
  body{margin:0;padding:0;background:#0f0f17;font-family:'Segoe UI',Arial,sans-serif;color:#e2e8f0}
  .wrap{max-width:560px;margin:40px auto;background:#1a1a2e;border-radius:16px;overflow:hidden;box-shadow:0 8px 32px rgba(0,0,0,.5)}
  .hero{background:linear-gradient(135deg,#6c63ff 0%,#3b82f6 100%);padding:48px 40px;text-align:center}
  .hero h1{margin:0;font-size:28px;color:#fff;letter-spacing:-0.5px}
  .hero p{margin:8px 0 0;color:rgba(255,255,255,.8);font-size:15px}
  .body{padding:36px 40px}
  .body p{margin:0 0 16px;line-height:1.7;color:#cbd5e1;font-size:15px}
  .btn{display:inline-block;padding:14px 32px;background:linear-gradient(135deg,#6c63ff,#3b82f6);color:#fff;text-decoration:none;border-radius:8px;font-weight:600;font-size:15px;margin-top:8px}
  .footer{padding:24px 40px;border-top:1px solid #2d2d44;text-align:center;color:#64748b;font-size:12px}
</style>
</head>
<body>
<div class="wrap">
  <div class="hero">
    <h1>🎉 Welcome, {{.Username}}!</h1>
    <p>Your account is ready.</p>
  </div>
  <div class="body">
    <p>Hi <strong>{{.Username}}</strong>,</p>
    <p>Thanks for signing up for <strong>{{.AppName}}</strong>. Your account (<em>{{.Email}}</em>) is now active and ready to use.</p>
    <p>You can log in and start submitting support tickets, tracking their progress, and getting help from our team.</p>
    <a href="{{.AppBaseURL}}/login" class="btn">Go to Dashboard →</a>
    <p style="margin-top:24px;font-size:13px;color:#64748b">If you didn't create this account, please ignore this email.</p>
  </div>
  <div class="footer">© {{.AppName}} · All rights reserved</div>
</div>
</body>
</html>`

// LoginAlert is an HTML email sent when a successful login occurs.
const LoginAlert = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>New login to {{.AppName}}</title>
<style>
  body{margin:0;padding:0;background:#0f0f17;font-family:'Segoe UI',Arial,sans-serif;color:#e2e8f0}
  .wrap{max-width:560px;margin:40px auto;background:#1a1a2e;border-radius:16px;overflow:hidden;box-shadow:0 8px 32px rgba(0,0,0,.5)}
  .hero{background:linear-gradient(135deg,#f59e0b 0%,#ef4444 100%);padding:48px 40px;text-align:center}
  .hero h1{margin:0;font-size:26px;color:#fff}
  .hero p{margin:8px 0 0;color:rgba(255,255,255,.85);font-size:14px}
  .body{padding:36px 40px}
  .body p{margin:0 0 16px;line-height:1.7;color:#cbd5e1;font-size:15px}
  .info-box{background:#0f0f17;border:1px solid #2d2d44;border-radius:10px;padding:18px 22px;margin:16px 0}
  .info-box p{margin:4px 0;font-size:14px;color:#94a3b8}
  .info-box strong{color:#e2e8f0}
  .footer{padding:24px 40px;border-top:1px solid #2d2d44;text-align:center;color:#64748b;font-size:12px}
</style>
</head>
<body>
<div class="wrap">
  <div class="hero">
    <h1>🔐 New Login Detected</h1>
    <p>We noticed a new sign-in to your account.</p>
  </div>
  <div class="body">
    <p>Hi <strong>{{.Username}}</strong>,</p>
    <p>A successful login was recorded for your <strong>{{.AppName}}</strong> account:</p>
    <div class="info-box">
      <p><strong>Email:</strong> {{.Email}}</p>
      <p><strong>Time:</strong> {{.LoginTime}}</p>
    </div>
    <p>If this was you, no action is needed. If you don't recognise this login, please change your password immediately.</p>
  </div>
  <div class="footer">© {{.AppName}} · Security Notification</div>
</div>
</body>
</html>`

// RoleAssigned is an HTML email sent when a role is assigned.
const RoleAssigned = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<title>Role updated – {{.AppName}}</title>
<style>
  body{margin:0;padding:0;background:#0f0f17;font-family:'Segoe UI',Arial,sans-serif;color:#e2e8f0}
  .wrap{max-width:560px;margin:40px auto;background:#1a1a2e;border-radius:16px;overflow:hidden;box-shadow:0 8px 32px rgba(0,0,0,.5)}
  .hero{background:linear-gradient(135deg,#10b981 0%,#3b82f6 100%);padding:48px 40px;text-align:center}
  .hero h1{margin:0;font-size:26px;color:#fff}
  .body{padding:36px 40px}
  .body p{margin:0 0 16px;line-height:1.7;color:#cbd5e1;font-size:15px}
  .badge{display:inline-block;background:#10b981;color:#fff;border-radius:6px;padding:4px 14px;font-size:14px;font-weight:600}
  .footer{padding:24px 40px;border-top:1px solid #2d2d44;text-align:center;color:#64748b;font-size:12px}
</style>
</head>
<body>
<div class="wrap">
  <div class="hero">
    <h1>🛡️ Role Updated</h1>
  </div>
  <div class="body">
    <p>Hi <strong>{{.Username}}</strong>,</p>
    <p>Your account permissions have been updated. You have been assigned the role:</p>
    <p><span class="badge">{{.Role}}</span></p>
    <p>This change is effective immediately. If you believe this was done in error, please contact your administrator.</p>
  </div>
  <div class="footer">© {{.AppName}} · Account Notification</div>
</div>
</body>
</html>`
// TicketUpdateData is the data bag for the ticket-updated notification email.
type TicketUpdateData struct {
	Username   string
	TicketID   string
	Title      string
	Status     string
	Feedback   string
	AppBaseURL string
}

const TicketUpdate = `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>Ticket Update: {{.Title}}</title>
<style>
  body{margin:0;padding:0;background-color:#f0f4f8 !important}
  a{color:#4f46e5;text-decoration:none}
  @media only screen and (max-width:600px){
    .email-card{border-radius:0 !important}
    .pad{padding:28px 20px !important}
    .pad-sm{padding:16px 20px !important}
  }
</style>
</head>
<body style="margin:0;padding:0;background-color:#f0f4f8;font-family:Helvetica,Arial,sans-serif">
<div style="width:100%;background-color:#f0f4f8;padding:40px 16px">
  <div class="email-card" style="max-width:600px;margin:0 auto;background:#ffffff;border-radius:16px;overflow:hidden;box-shadow:0 4px 24px rgba(0,0,0,.10)">

    <!-- Top gradient bar -->
    <div style="height:5px;background:linear-gradient(90deg,#6366f1,#8b5cf6,#06b6d4)"></div>

    <!-- Header -->
    <div class="pad" style="padding:36px 44px 28px;border-bottom:1px solid #e8edf2">
      <!-- Logo row -->
      <table cellpadding="0" cellspacing="0" border="0" style="margin-bottom:22px">
        <tr>
          <td style="vertical-align:middle">
            <div style="width:36px;height:36px;background:linear-gradient(135deg,#6366f1,#8b5cf6);border-radius:9px;text-align:center;line-height:36px;font-size:18px">⚡</div>
          </td>
          <td style="vertical-align:middle;padding-left:10px">
            <span style="font-size:17px;font-weight:700;color:#1e293b;letter-spacing:-0.3px">Magnet Support</span>
          </td>
        </tr>
      </table>
      <h1 style="margin:0 0 8px;font-size:24px;font-weight:700;color:#0f172a;letter-spacing:-0.5px">Your ticket has been updated</h1>
      <p style="margin:0;font-size:14px;color:#475569">We have a new update regarding your support request.</p>
    </div>

    <!-- Status strip -->
    <div class="pad-sm" style="padding:18px 44px;background:#f8f9ff;border-bottom:1px solid #e8edf2">
      <table cellpadding="0" cellspacing="0" border="0">
        <tr>
          <td style="font-size:11px;font-weight:700;color:#64748b;text-transform:uppercase;letter-spacing:0.1em;vertical-align:middle;padding-right:14px">Current Status</td>
          <td style="vertical-align:middle">
            <span style="display:inline-block;padding:5px 14px;background:#ede9fe;color:#4f46e5;border-radius:100px;font-size:12px;font-weight:700;text-transform:uppercase;letter-spacing:0.06em">● {{.Status}}</span>
          </td>
        </tr>
      </table>
    </div>

    <!-- Body -->
    <div class="pad" style="padding:36px 44px">

      <p style="margin:0 0 24px;font-size:16px;color:#1e293b;line-height:1.6">Hi <strong style="color:#0f172a;font-weight:700">{{.Username}}</strong>,</p>

      <!-- Ticket card -->
      <div style="background:#f8fafc;border:1px solid #e2e8f0;border-radius:12px;padding:18px 22px;margin:0 0 28px">
        <table cellpadding="0" cellspacing="0" border="0" width="100%">
          <tr>
            <td style="font-size:22px;vertical-align:top;padding-right:14px;width:34px">🎫</td>
            <td style="vertical-align:top">
              <p style="margin:0 0 4px;font-size:11px;font-weight:700;color:#64748b;text-transform:uppercase;letter-spacing:0.08em">Support Ticket</p>
              <p style="margin:0 0 4px;font-size:15px;font-weight:700;color:#0f172a">{{.Title}}</p>
              <p style="margin:0;font-size:12px;color:#64748b;font-family:'Courier New',monospace">#{{.TicketID}}</p>
            </td>
          </tr>
        </table>
      </div>

      <!-- Divider -->
      <div style="height:1px;background:#e8edf2;margin:0 0 28px"></div>

      <!-- Message section -->
      <p style="margin:0 0 12px;font-size:11px;font-weight:700;color:#6366f1;text-transform:uppercase;letter-spacing:0.12em">✦ Message from our team</p>
      <div style="background:#f5f3ff;border:1px solid #ddd6fe;border-left:4px solid #6366f1;border-radius:12px;padding:22px 26px;margin:0 0 36px">
        <p style="margin:0;font-size:15px;line-height:1.85;color:#1e293b;white-space:pre-wrap">{{.Feedback}}</p>
      </div>

      <!-- CTA — bulletproof table-based button -->
      <div style="text-align:center;padding:4px 0 8px">
        <p style="margin:0 0 22px;font-size:14px;color:#475569;line-height:1.7">View the full ticket history, reply to our team,<br>or check the latest status in your dashboard.</p>
        <table cellpadding="0" cellspacing="0" border="0" style="margin:0 auto">
          <tr>
            <td align="center" bgcolor="#5b5fc7" style="border-radius:10px;background-color:#5b5fc7">
              <a href="{{.AppBaseURL}}/tickets" target="_blank"
                 style="display:inline-block;padding:14px 40px;background-color:#5b5fc7;color:#ffffff;text-decoration:none;border-radius:10px;font-size:15px;font-weight:700;font-family:Helvetica,Arial,sans-serif;letter-spacing:0.2px;mso-padding-alt:0;border:1px solid #5b5fc7">
                View My Ticket &rarr;
              </a>
            </td>
          </tr>
        </table>
      </div>

    </div>

    <!-- Footer -->
    <div style="height:1px;background:#e8edf2"></div>
    <div style="padding:28px 44px;text-align:center;background:#fafbff">
      <p style="margin:0 0 8px;font-size:14px;font-weight:700;color:#6366f1">⚡ Magnet Support</p>
      <p style="margin:0 0 14px;font-size:12px;color:#64748b;line-height:1.7">You received this email because you have an active support ticket.<br>We are dedicated to resolving every issue as quickly as possible.</p>
      <p style="margin:0;font-size:12px;color:#94a3b8">
        <a href="{{.AppBaseURL}}" style="color:#6366f1;text-decoration:none">Visit Dashboard</a>
        <span style="color:#cbd5e1">&nbsp;&middot;&nbsp;</span>
        <a href="{{.AppBaseURL}}/tickets" style="color:#6366f1;text-decoration:none">My Tickets</a>
        <span style="color:#cbd5e1">&nbsp;&middot;&nbsp;</span>
        <span style="color:#94a3b8">&copy; 2025 Magnet Support</span>
      </p>
    </div>

  </div>
</div>
</body>
</html>`

