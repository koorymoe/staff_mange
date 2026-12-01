// Package core — نواة v2: منو الشخص (Actor)، شنو يسوي (Action)، والمحرك يقرر.
// كل مسار بالـAPI يمر من هنا. ماكو طريق ثاني.
package core

import "context"

// Kind نوع اللي ينادي الـAPI. API واحد يخدم الكل، والنوع يحدد شنو يگدر يوصل.
type Kind string

const (
	Anonymous Kind = "anonymous" // بلا دخول — المسارات العامة بس
	Staff     Kind = "staff"     // موظف بالنظام
	Customer  Kind = "customer"  // زبون من تطبيق الزبائن
	Agent     Kind = "agent"     // وكيل ذكاء — إله حساب ومنصب مثل الموظف
	Partner   Kind = "partner"   // شريك خارجي بمفتاح (مثل البروشور)
)

// Actor منو اللي ينادي هسه. ينبني مرة وحدة بالطلب (من التوكن أو المفتاح).
type Actor struct {
	Kind    Kind
	ID      string // حساب الموظف أو الزبون أو الوكيل أو الشريك
	IsOwner bool   // المالك — العبور العام الوحيد، وبرمز موجود وفعال بس
}

type actorKey struct{}

func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom يرجع اللي ينادي. بلا ممثل = Anonymous (مو nil، حتى ما ينكسر شي).
func ActorFrom(ctx context.Context) Actor {
	if a, ok := ctx.Value(actorKey{}).(Actor); ok {
		return a
	}
	return Actor{Kind: Anonymous}
}
