package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/forgebox/forgebox/internal/model"
)

type Store struct { Dir string }

func New(dir string) *Store { return &Store{Dir: dir} }

func (s *Store) ensure() error { return os.MkdirAll(s.Dir, 0700) }
func (s *Store) path(id string) string { return filepath.Join(s.Dir, id+".json") }

func (s *Store) Create(c model.Container) (model.Container, error) {
	if err := s.ensure(); err != nil { return c, err }
	if c.ID == "" { b:=make([]byte, 8); if _,e:=rand.Read(b); e!=nil{return c,e}; c.ID=hex.EncodeToString(b) }
	now:=time.Now().UTC(); c.CreatedAt=now; c.UpdatedAt=now
	if err:=s.Save(c); err!=nil{return c,err}; return c,nil
}
func (s *Store) Save(c model.Container) error {
	if len(c.ID)!=16 { return errors.New("invalid container ID") }; if _,e:=hex.DecodeString(c.ID);e!=nil{return errors.New("invalid container ID")}
	if err:=s.ensure(); err!=nil{return err}
	c.UpdatedAt=time.Now().UTC()
	b,err:=json.MarshalIndent(c,"","  "); if err!=nil{return err}
	tmp:=s.path(c.ID)+".tmp"
	if err=os.WriteFile(tmp,b,0600); err!=nil{return err}
	if err=os.Rename(tmp,s.path(c.ID)); err!=nil{_ = os.Remove(tmp); return err}; return nil
}
func (s *Store) Get(idOrName string) (model.Container,error) {
	items,err:=s.List(); if err!=nil{return model.Container{},err}
	for _,c:=range items { if c.ID==idOrName || c.Name==idOrName{return c,nil} }
	return model.Container{},os.ErrNotExist
}
func (s *Store) List() ([]model.Container,error) {
	if err:=s.ensure(); err!=nil{return nil,err}; entries,err:=os.ReadDir(s.Dir); if err!=nil{return nil,err}
	out:=make([]model.Container,0)
	for _,e:=range entries { if e.IsDir() || !strings.HasSuffix(e.Name(),".json"){continue}; b,er:=os.ReadFile(filepath.Join(s.Dir,e.Name())); if er!=nil{return nil,er}; var c model.Container; if er=json.Unmarshal(b,&c); er!=nil{return nil,fmt.Errorf("read metadata %s: %w",e.Name(),er)}; if len(c.ID)!=16 {return nil,fmt.Errorf("invalid container ID in %s",e.Name())}; if _,er=hex.DecodeString(c.ID);er!=nil||e.Name()!=c.ID+".json"{return nil,fmt.Errorf("invalid container ID in %s",e.Name())}; out=append(out,c) }
	return out,nil
}
func (s *Store) Delete(idOrName string) error { c,e:=s.Get(idOrName); if e!=nil{return e}; if c.State==model.Running{return errors.New("cannot remove a running container")}; return os.Remove(s.path(c.ID)) }
