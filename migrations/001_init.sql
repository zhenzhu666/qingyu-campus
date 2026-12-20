SET NAMES utf8mb4;
CREATE TABLE IF NOT EXISTS users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  email VARCHAR(254) CHARACTER SET ascii COLLATE ascii_general_ci NOT NULL,
  password_hash VARCHAR(255) NOT NULL,
  role ENUM('STUDENT','HR') NOT NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id), UNIQUE KEY ux_users_email (email)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS jobs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  hr_id BIGINT UNSIGNED NOT NULL,
  title VARCHAR(100) NOT NULL,
  city VARCHAR(40) NOT NULL,
  description TEXT NOT NULL,
  requirements TEXT NOT NULL,
  status ENUM('DRAFT','OPEN','CLOSED') NOT NULL DEFAULT 'DRAFT',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  KEY ix_owner (hr_id,status), KEY ix_open (status,id),
  CONSTRAINT fk_job_hr FOREIGN KEY (hr_id) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

-- One row per student. Updates use revision as a compare-and-swap guard.
CREATE TABLE IF NOT EXISTS resumes (
  student_id BIGINT UNSIGNED NOT NULL,
  revision BIGINT UNSIGNED NOT NULL,
  draft_json JSON NULL,
  draft_key VARCHAR(160) NULL,
  confirmed_json JSON NULL,
  confirmed_key VARCHAR(160) NULL,
  PRIMARY KEY (student_id),
  CONSTRAINT fk_resume_owner FOREIGN KEY (student_id) REFERENCES users(id) ON DELETE RESTRICT,
  CHECK ((draft_json IS NULL) = (draft_key IS NULL)),
  CHECK ((confirmed_json IS NULL) = (confirmed_key IS NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS applications (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  job_id BIGINT UNSIGNED NOT NULL,
  student_id BIGINT UNSIGNED NOT NULL,
  resume_snapshot JSON NOT NULL,
  file_key VARCHAR(160) NOT NULL,
  job_snapshot JSON NOT NULL,
  status ENUM('SUBMITTED','VIEWED') NOT NULL DEFAULT 'SUBMITTED',
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id),
  UNIQUE KEY ux_student_job (student_id,job_id),
  KEY ix_job_time (job_id,created_at,id),
  KEY ix_student_time (student_id,created_at,id),
  CONSTRAINT fk_application_job FOREIGN KEY (job_id) REFERENCES jobs(id) ON DELETE RESTRICT,
  CONSTRAINT fk_application_student FOREIGN KEY (student_id) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS analyses (
  application_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
  state ENUM('RUNNING','SUCCEEDED','FAILED') NOT NULL,
  attempt_id VARCHAR(64) NOT NULL,
  model VARCHAR(64) NOT NULL,
  prompt_version VARCHAR(32) NOT NULL,
  result_json JSON NULL,
  error_code VARCHAR(40) NOT NULL DEFAULT '',
  elapsed_ms INT NOT NULL DEFAULT 0,
  input_tokens INT NOT NULL DEFAULT 0,
  output_tokens INT NOT NULL DEFAULT 0,
  updated_at DATETIME(3) NOT NULL,
  CONSTRAINT fk_analysis_application FOREIGN KEY (application_id) REFERENCES applications(id) ON DELETE RESTRICT,
  CHECK ((state='SUCCEEDED') = (result_json IS NOT NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
