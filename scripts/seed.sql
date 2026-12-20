SET NAMES utf8mb4;
-- Reserved owner for the two samples. No usable login credential.
START TRANSACTION;
INSERT INTO users (email,password_hash,role) VALUES ('campus@example.invalid','!','HR')
ON DUPLICATE KEY UPDATE id=id;
SET @owner = (SELECT id FROM users WHERE email='campus@example.invalid' AND password_hash='!' AND role='HR');
INSERT INTO jobs (hr_id,title,city,description,requirements,status)
SELECT @owner,'Go 后端开发实习生','武汉','参与校园服务平台的后端开发，负责预约、消息通知等功能的接口设计与实现。与前端同学一起完成接口联调，编写单元测试并参与代码评审。','熟悉 Go 基础语法、HTTP 协议及 MySQL，能使用 Git 协作。有课程项目或开源项目经历者优先。','OPEN'
WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE hr_id=@owner AND status='OPEN');
INSERT INTO jobs (hr_id,title,city,description,requirements,status)
SELECT @owner,'数据分析实习生','武汉','整理业务数据并制作报表。','掌握 SQL 和 Python。','DRAFT'
WHERE NOT EXISTS (SELECT 1 FROM jobs WHERE hr_id=@owner AND status='DRAFT');
COMMIT;
