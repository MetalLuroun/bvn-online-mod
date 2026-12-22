package {
    import flash.display.Sprite;
    public final class MenuAddon extends Sprite {
        public function pads(settings:Object):Object{
            var clock:Object={settings:settings,one:0,two:0,blocked:0};
            return {one:new OnlinePad(clock,true),two:new OnlinePad(clock,false),counter:clock};
        }
        public function extend(base:Object,open:Function):Object{
            var menu:OnlineMenu=new OnlineMenu();
            menu.original=base;
            menu.open=open;
            return menu;
        }
    }
}
