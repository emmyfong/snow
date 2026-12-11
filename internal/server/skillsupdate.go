package server

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/emmyfong/snow/internal/files"
	"github.com/emmyfong/snow/internal/skills"
	"github.com/emmyfong/snow/pkg/api"
)

type skillReview struct {
	name        string
	fingerprint [32]byte
	files       []api.SkillFileDiff
}

type skillsWorker struct {
	ctx    sideContext
	review *skillReview
}

func (w *skillsWorker) run(job skillJob) api.SkillsState {
	var err error
	var notice string
	global, e := skills.GlobalDir()
	project := skills.ProjectDir(files.OSPath(w.ctx.Folder, w.ctx.Distro))
	if e != nil {
		err = e
	} else if job.action != "refresh" {
		err = skills.ValidName(job.name)
	}
	if err == nil {
		copyDir, globalDir := filepath.Join(project, job.name), filepath.Join(global, job.name)
		switch job.action {
		case "copy":
			w.review = nil
			err = skills.Copy(globalDir, project, job.name)
		case "refresh":
			w.review = nil
		case "review":
			err = w.readReview(job.name, copyDir, globalDir)
		case "replace":
			if w.review == nil || w.review.name != job.name {
				err = errors.New("review this skill's changes before replacing it")
				break
			}
			fingerprint, e := skills.Fingerprint(copyDir, globalDir)
			if e != nil {
				err = e
			} else if fingerprint != w.review.fingerprint {
				err = errors.New("skill files changed since review; review again")
			}
			expected := w.review.fingerprint
			w.review = nil
			if err == nil {
				root, e := skills.BackupRoot()
				err = e
				if err == nil {
					var replacement skills.Replacement
					replacement, err = skills.ReplaceReviewed(copyDir, globalDir, root, time.Now(), expected)
					if replacement.Backup != "" {
						notice = "Backup: " + replacement.Backup
					}
					if replacement.Recovery != "" {
						notice += "; Recovery original: " + replacement.Recovery
					}
				}
			}
		}
	}
	st := readSkills(w.ctx)
	if w.review != nil {
		st.ReviewName, st.Review = w.review.name, w.review.files
	}
	if validationErr := st.Validate(); validationErr != nil {
		w.review = nil
		st.ReviewName = ""
		st.Review = nil
		err = fmt.Errorf("review is unavailable: %w", validationErr)
	}
	if err != nil {
		st.NoticeTitle = "Skill update failed"
		st.Notice = err.Error()
		if notice != "" {
			st.Notice += "; " + notice
		}
	} else if notice != "" {
		st.NoticeTitle = "Skill replaced"
		st.Notice = notice
	}
	return st
}
func (w *skillsWorker) readReview(name, copyDir, globalDir string) error {
	w.review = nil
	before, err := skills.Fingerprint(copyDir, globalDir)
	if err != nil {
		return err
	}
	diff, err := skills.Diff(copyDir, globalDir)
	if err != nil {
		return err
	}
	after, err := skills.Fingerprint(copyDir, globalDir)
	if err != nil {
		return err
	}
	if before != after {
		return errors.New("skill files changed while reading the review; review again")
	}
	if len(diff) == 0 {
		return errors.New("this copy is the same as global")
	}
	review := &skillReview{name: name, fingerprint: after}
	for _, d := range diff {
		review.files = append(review.files, api.SkillFileDiff{Path: d.Path, Kind: d.Kind, Before: d.Before, After: d.After})
	}
	st := api.SkillsState{Review: review.files}
	if err = st.Validate(); err != nil {
		return fmt.Errorf("review is unavailable: %w", err)
	}
	w.review = review
	return nil
}
