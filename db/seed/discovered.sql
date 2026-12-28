-- Reviewed output of cmd/discover. Every line was checked: careers-page links, or a
-- name guess whose board shows the right company. Loaded by `make db-seed`.
INSERT INTO companies (name, ats, ats_slug) VALUES ('TransPerfect', 'smartrecruiters', 'transperfect') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Keywords Studios', 'smartrecruiters', 'keywordsstudios') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Language Services Associates', 'smartrecruiters', 'languageservicesassociates') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('GLOBO Language Solutions', 'ashby', 'Globo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Phrase', 'ashby', 'phrase') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TELUS Digital', 'ashby', 'telus-digital') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Smartling', 'greenhouse', 'smartling') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ElaN Languages', 'recruitee', 'elan') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Pixelogic Media', 'workable', 'pixelogicmedia') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- 2026-12-09: Lilt was found through its careers-page link. The Workable boards below
-- were confirmed by the board's own registered company name; they had no open jobs that
-- day, which is why discovery (which needs at least one job to trust a guess) skipped
-- them. The scanner now checks them every hour.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lilt', 'ashby', 'lilt-corporate') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Acolad', 'workable', 'acolad') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Akorbi', 'workable', 'akorbi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Capita Translation and Interpreting', 'workable', 'capita-translation-and-interpreting') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Gengo', 'workable', 'gengo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Linguistica International', 'workable', 'linguisticainternational') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lionbridge', 'workable', 'lionbridge') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ProTranslating', 'workable', 'protranslating') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TransPerfect', 'workable', 'transperfect') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Word360', 'workable', 'word360') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- BambooHR and Breezy (step 6b-2b): boards found by the earlier Python tool and checked
-- live before merging.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Day Translations', 'bamboohr', 'daytranslations') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Linguava Interpreters', 'bamboohr', 'linguava') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('CLEAR Global', 'bamboohr', 'clear') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Jeenie', 'breezy', 'jeenie') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- 2026-12-09, after Teamtailor and Personio (step 6b-3): discovery with 10 ATS types,
-- each name guess checked against the board's job titles or registered company name.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Argos Multilingual', 'bamboohr', 'argosmultilingual') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Acclaro', 'bamboohr', 'acclaro') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Datamundi', 'bamboohr', 'datamundi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Supertext', 'personio', 'supertext') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lingsoft', 'teamtailor', 'lingsoft') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Plint', 'teamtailor', 'plint') ON CONFLICT (ats, ats_slug) DO NOTHING;

-- Removed: workable/adastra is Adastra (data consulting), not Ad Astra (interpreting).
-- The names differ by one space; it was added on the name match alone. Its jobs go
-- first, so none are left behind without a company to close them. Safe to re-run.
DELETE FROM jobs WHERE company_id IN (SELECT id FROM companies WHERE ats = 'workable' AND ats_slug = 'adastra');
DELETE FROM companies WHERE ats = 'workable' AND ats_slug = 'adastra';
-- Workday and UKG (step 6d), found through the companies' careers-page links, and
-- LanguageWire's Workable board, linked from its careers page.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Centific', 'workday', 'centific.wd1.Centific_Global') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sorenson Communications', 'ukg', 'recruiting2.SOR1001SORE.1fe5e40e-4e0c-4b11-86e3-9a8e1f396263') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LanguageWire', 'workable', 'languagewire') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LanguageLine Solutions', 'workday', 'languageline.wd5.LLS_Careers') ON CONFLICT (ats, ats_slug) DO NOTHING;

-- Paused: Centific's Workday site sits behind a Cloudflare bot check (cf-mitigated:
-- challenge) that only a real browser passes. job-radar doesn't get around such checks,
-- so Centific is no longer scanned, and its jobs are closed so nobody gets alerts for
-- postings we can no longer confirm are open. Reactivate it if the check goes away.
UPDATE companies SET active = false WHERE ats = 'workday' AND ats_slug = 'centific.wd1.Centific_Global';
UPDATE jobs SET closed_at = now()
WHERE closed_at IS NULL
  AND company_id IN (SELECT id FROM companies WHERE ats = 'workday' AND ats_slug = 'centific.wd1.Centific_Global');

-- 2026-12-25: found from watchlist-more.txt, each name guess checked against its board.
-- Left out: continental (tyres), diuna (a test board), united, liberty (other companies),
-- turing and invisibletechnologies (no language jobs on these boards).
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lilt', 'ashby', 'lilt-production') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Terra Translations', 'ashby', 'terra') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ElevenLabs', 'ashby', 'elevenlabs') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Anyone AI', 'ashby', 'anyone-ai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Baystate Interpreters', 'workable', 'baystate-interpreters') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Expansion International', 'workable', 'expansion-international') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Prisma International', 'workable', 'prisma-3') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Focus Interpreting', 'workable', 'focus-interpreting') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('DATAMARK', 'workable', 'datamark-inc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Side', 'workable', 'sideinc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Testronic', 'workable', 'testronic') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Keywords Studios', 'workable', 'keywords-intl1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Shamil Translation', 'breezy', 'shamil-translation') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('CLFC Healthcare and Communications', 'breezy', 'clf-healthcare-and-communications') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Bond Communications', 'breezy', 'bond') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Center for Hearing and Deaf Services', 'breezy', 'center-for-hearing-and-deaf-services-inc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Context Global', 'bamboohr', 'contextglobal') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('DOLATEL', 'personio', 'dolatel') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Altagram', 'personio', 'altagramgroup') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SOSi', 'smartrecruiters', 'SOSi1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SOC Language Solutions', 'smartrecruiters', 'SOCLanguageSolutions') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Affordable Language Services', 'smartrecruiters', 'AffordableLanguageServices') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lingo Chaps', 'smartrecruiters', 'LingoChapsTranslationServices') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cloudberry', 'smartrecruiters', 'Cloudberry') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Millennium Translations', 'smartrecruiters', 'MILLENNIUMTRANSLATIONSLTD') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Meridial', 'greenhouse', 'agency') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Powerling', 'workable', 'powerling') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Avantpage', 'bamboohr', 'avantpage') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Eriksen Translations', 'bamboohr', 'eriksen') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cadence Translate', 'bamboohr', 'cadencetranslate') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('CETRA Language Solutions', 'smartrecruiters', 'cetralanguagesolutions') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Interprefy', 'bamboohr', 'interprefy') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('AA Global Language Services', 'teamtailor', 'aaglobal') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sign Solutions', 'smartrecruiters', 'signsolutions') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Questel', 'bamboohr', 'questel') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lokalise', 'greenhouse', 'lokalise') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Rev', 'ashby', 'rev') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('3Play Media', 'greenhouse', '3playmedia') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Daily Transcription', 'smartrecruiters', 'dailytranscription') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Speechmatics', 'ashby', 'speechmatics') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Deluxe', 'workday', 'bydeluxe.wd5.Deluxe_External') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Toloka', 'greenhouse', 'toloka') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Scale AI', 'greenhouse', 'scaleai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Prolific', 'greenhouse', 'prolific') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SuperAnnotate', 'lever', 'superannotate') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LXT', 'bamboohr', 'lxt') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Innodata', 'lever', 'innodata') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sama', 'greenhouse', 'samainc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Labelbox', 'greenhouse', 'labelbox') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cohere', 'ashby', 'cohere') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Duolingo', 'breezy', 'duolingo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Babbel', 'ashby', 'babbel') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Preply', 'ashby', 'preply') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TransPerfect', 'recruitee', 'transperfect') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Volga Partners', 'workable', 'volga-partners') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- A real board with no open jobs on 2026-12-25.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Voyce Global', 'workable', 'voyce-global') ON CONFLICT (ats, ats_slug) DO NOTHING;

-- 2026-12-25: more boards with language jobs, each found through its own job pages.
INSERT INTO companies (name, ats, ats_slug) VALUES ('Language Services Associates', 'lever', 'lsaweb') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('ICS', 'workable', 'ics') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Wing Assistant', 'lever', 'getwingapp') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Isentia', 'teamtailor', 'isentia-1732508121') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Kabam', 'lever', 'kabam') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('PSI CRO', 'smartrecruiters', 'PSICRO') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Infopro Learning', 'recruitee', 'infoprolearning') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SK hynix America', 'greenhouse', 'skhynixamerica') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('PeopleCert', 'workable', 'peoplecert') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LG2', 'recruitee', 'lg2grp') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LRN', 'workable', 'lrn-corporation') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- 2026-12-28: found by reading the job titles on 35,000 public job boards (make discover-boards)
-- and by name (watchlist-index.txt). Left out: volunteer work, second copies of one board, and
-- titles that only look like language work (parts interpreters, clinical raters, energy raters).
-- Interpreting, translation and transcription companies
INSERT INTO companies (name, ats, ats_slug) VALUES ('Language Doctors', 'bamboohr', 'languagedoctors') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Geneva Worldwide', 'bamboohr', 'genevaworldwide') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Organica Interpreting', 'bamboohr', 'organicaic') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Capitol Language Services', 'bamboohr', 'capitollanguageservices') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TrustPoint.One', 'bamboohr', 'trustpointone') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LanguageBird', 'bamboohr', 'languagebird') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Intellectix', 'bamboohr', 'intellectix') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('GK', 'bamboohr', 'gk') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Liberty Language Services', 'workable', 'liberty-language-services') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Hanna Interpreting Services', 'workable', 'hanna-interpreting-services-llc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Language Empire', 'workable', 'empire-group-1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Bhaasha', 'workable', 'bhaasha') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Two95 International', 'workable', 'two95-international-inc-3') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TLA', 'workable', 'the-logical-answer') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('1-StopAsia', 'workable', '1-stopasia') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Habitat Learn', 'workable', 'habitat-learn-inc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Neal R. Gross', 'workable', 'nrgco') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Interprenet', 'recruitee', 'interprenet') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Wordbank', 'recruitee', 'wordbank') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('eScribers', 'greenhouse', 'escribers') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Prevail', 'greenhouse', 'prevail') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('OLIVER Transcreation', 'greenhouse', 'olivertranscreation') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Core One', 'greenhouse', 'coreone') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Global Dimensions', 'greenhouse', 'globaldimensionsllc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Literably', 'smartrecruiters', 'Literably') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Center for Applied Linguistics', 'smartrecruiters', 'CenterForAppliedLinguistics') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Epiq', 'workday', 'epiqsystems.wd503.Epiq_Careers') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Medigo', 'personio', 'medigo') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- AI training and speech data
INSERT INTO companies (name, ats, ats_slug) VALUES ('10x Team', 'ashby', '10xteam') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Surge AI', 'ashby', 'surge-ai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Encord', 'ashby', 'encord') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Deepgram', 'ashby', 'Deepgram') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Snorkel AI', 'greenhouse', 'snorkelai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Innodata', 'greenhouse', 'innodatainc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SpaceX', 'greenhouse', 'spacexglobal') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Speechify', 'greenhouse', 'speechify') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('AssemblyAI', 'greenhouse', 'assemblyai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Otter.ai', 'greenhouse', 'otterai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Blueprint Technologies', 'greenhouse', 'bpcs') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sigma AI', 'teamtailor', 'sigmaai') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Omilia', 'workable', 'omilia-natural-language-solutions-ua-ltd') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Chemin', 'workable', 'chemin') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('CloudFactory', 'workable', 'cloudfactory') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Label Your Data', 'workable', 'labelyourdata') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Weekday AI', 'workable', 'weekday-1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cross Border Talents', 'workable', 'crossbordertalents') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Xenon7', 'workable', 'xenon7') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Apna', 'workable', 'apna') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Mindy', 'lever', 'mindy') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Lifted (Upwork)', 'smartrecruiters', 'LiftedanUpworkCompany') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Digital Divide Data', 'smartrecruiters', 'DigitalDivideData') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('David Kennedy Recruitment', 'teamtailor', 'davidkennedyrecruitment') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Unifonic', 'recruitee', 'unifonic') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- Games, media and language learning
INSERT INTO companies (name, ats, ats_slug) VALUES ('2K', 'greenhouse', '2k') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('KRAFTON', 'greenhouse', 'krafton') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Nex', 'greenhouse', 'nex') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Crunchyroll', 'greenhouse', 'crunchyroll') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('MrBeast', 'greenhouse', 'aplayers') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Duolingo', 'greenhouse', 'duolingo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('IXL Learning', 'greenhouse', 'ixllearning') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('D2L', 'greenhouse', 'd2l') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('NEOWIZ', 'lever', 'neowiz') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SNK', 'workable', 'snk') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Nelson Education', 'workable', 'nelson-education') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Streamline Studios', 'bamboohr', 'streamlinestudios') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Ubisoft', 'smartrecruiters', 'Ubisoft2') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Média-Participations', 'smartrecruiters', 'MEDIAPARTICIPATIONS') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('INKR', 'breezy', 'inkr') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Busuu', 'teamtailor', 'busuu') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cambly', 'ashby', 'cambly') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Mango Languages', 'bamboohr', 'mangolanguages') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('iTalki', 'smartrecruiters', 'italki') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Pink University', 'personio', 'pink-university-gmbh') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- Hospitals, schools, courts, public bodies and charities
INSERT INTO companies (name, ats, ats_slug) VALUES ('City of New York', 'smartrecruiters', 'CityOfNewYork') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Northwestern Medicine', 'smartrecruiters', 'NorthwesternMedicine') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Stanford Medicine Children''s Health', 'smartrecruiters', 'StanfordMedicineChildrensHealth') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Munson Healthcare', 'smartrecruiters', 'MunsonHealthcare1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Siloam Hospitals', 'smartrecruiters', 'SiloamCareers') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('MedHealth', 'smartrecruiters', 'MedHealth3') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('HSMC', 'smartrecruiters', 'HSMC1') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Iqarus', 'smartrecruiters', 'Iqarus') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('WACSI', 'smartrecruiters', 'WACSI') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cabarrus Rowan Community Health Centers', 'bamboohr', 'crchc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Salina Family Healthcare Center', 'bamboohr', 'salinahealth') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('West Central District Health Department', 'bamboohr', 'wcdhd') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Superior Court of Humboldt County', 'bamboohr', 'humboldtsuperiorcourt') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Fifth Judicial Circuit of Florida', 'bamboohr', 'circuit5') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('GLAD', 'bamboohr', 'gladinc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('MOSAIC', 'bamboohr', 'mosaicbc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Canadian Council for Indigenous Business', 'bamboohr', 'ccib') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Northwest AEA', 'bamboohr', 'nwaea') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('East Central University', 'bamboohr', 'ecokedu') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Ashesi University', 'bamboohr', 'ashesi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Tahoe Truckee Unified School District', 'teamtailor', 'tahoetruckeeusd') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Grace Health', 'breezy', 'grace-health') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('SikhRI', 'breezy', 'sikhri') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('TheraPeds', 'workable', 'therapedspartners') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Avamere Skilled Advisors', 'workable', 'avamere-skilled-advisors-llc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Ukraine2EU Programme', 'workable', 'ukraine-2-eu') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Moonshot', 'workable', 'moonshot') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Médecins Sans Frontières', 'recruitee', 'msf') ON CONFLICT (ats, ats_slug) DO NOTHING;
-- Other employers with their own translators and interpreters
INSERT INTO companies (name, ats, ats_slug) VALUES ('Coupang', 'greenhouse', 'coupang') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Coupang', 'greenhouse', 'coupanginternal') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Guidepoint', 'greenhouse', 'guidepoint') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Reolink', 'greenhouse', 'reolink') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Decima International', 'greenhouse', 'decimainternational') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Goken America', 'greenhouse', 'gokenamericallc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Gap International', 'greenhouse', 'gapinternational') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Infomedia', 'greenhouse', 'infomedia') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Athletics', 'greenhouse', 'athleticsbaseballops') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Philadelphia Phillies', 'greenhouse', 'philliesbaseballoperations') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('42dot', 'ashby', '42dot') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('KAYAK', 'ashby', 'KAYAK') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Channel Corp', 'lever', 'zoyi') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('FARFETCH', 'lever', 'farfetch') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('WSD', 'bamboohr', 'wsd') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Konare Law', 'bamboohr', 'konarelaw') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('G Mining Ventures', 'bamboohr', 'gminingventures') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Toters', 'bamboohr', 'toters') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Astroscale', 'bamboohr', 'astroscale') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Couples Resorts', 'bamboohr', 'couples') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('BLJ Worldwide', 'bamboohr', 'bljworldwide') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Westwing', 'personio', 'westwing') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Nudge', 'teamtailor', 'nudge-1724058604') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Tsugami America', 'teamtailor', 'tsugamiamerica') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('LINE MAN Wongnai', 'breezy', 'wongnai-media-co-ltd') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Futamura USA', 'breezy', 'futamura-usa-inc') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Cesna Recruitment', 'workable', 'cesna-group-2') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Atlean World', 'workable', 'atleanworld') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('DFDL', 'workable', 'dfdl') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Advanced Automation Corporation', 'workable', 'aac-usa') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Wise', 'smartrecruiters', 'Wise') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Sutherland', 'smartrecruiters', 'Sutherland') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('QIMA', 'smartrecruiters', 'QIMA') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('Deloitte', 'smartrecruiters', 'Deloitte6') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('AUTENTI', 'smartrecruiters', 'AUTENTISpZOo') ON CONFLICT (ats, ats_slug) DO NOTHING;
INSERT INTO companies (name, ats, ats_slug) VALUES ('A Good Company', 'smartrecruiters', 'AGoodCompany') ON CONFLICT (ats, ats_slug) DO NOTHING;
