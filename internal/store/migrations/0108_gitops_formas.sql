-- GitOps 4/7, otras formas del repo (encargo 160): besides one folder per
-- environment on one branch ('carpetas', the recommended form and the one
-- every app had), an app can keep one branch per environment ('ramas') or
-- one repository per environment ('repos').
-- forma: which of the three; lugares: where each environment lives when it
-- is not the default, as {"pruebas": {"repo": "owner/app-config-pruebas",
-- "rama": "pruebas"}}. An environment left out lives on a branch named
-- after it ('ramas') or in the repository named <repo>-<environment>
-- ('repos'); production always lives on the app's repository and branch.
-- Only adds: two defaulted columns the previous version never reads, so it
-- keeps writing every app as 'carpetas', which is what the default says.
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS forma TEXT NOT NULL DEFAULT 'carpetas';
ALTER TABLE app_gitops DROP CONSTRAINT IF EXISTS app_gitops_forma_check;
ALTER TABLE app_gitops ADD CONSTRAINT app_gitops_forma_check
    CHECK (forma IN ('carpetas', 'ramas', 'repos'));
ALTER TABLE app_gitops ADD COLUMN IF NOT EXISTS lugares JSONB NOT NULL DEFAULT '{}';
